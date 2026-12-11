"""Connect a running JioTV-Go instance to Dispatcharr."""

import gzip
import io
import json
import re
from pathlib import Path
from urllib.parse import urlsplit

import requests
from django.db import transaction

SOURCE_NAME = "JioTV-Go"
OWNER_KEY = "jiotv_go_integration"
XMLTV_ROOT = re.compile(rb"<tv(?:\s|/?>)")


def _http_url(value):
    value = value.strip()
    parsed = urlsplit(value)
    if (
        len(value) > 1000
        or parsed.scheme not in ("http", "https")
        or not parsed.hostname
        or parsed.username is not None
        or parsed.password is not None
        or parsed.fragment
        or any(char.isspace() for char in value)
    ):
        raise ValueError("Enter a valid HTTP or HTTPS URL without embedded credentials.")
    return value


def _source_urls(settings):
    base = settings.get("server_url") or ""
    if base.strip():
        base = _http_url(base).rstrip("/")
        if urlsplit(base).query:
            raise ValueError("Put query parameters in the URL overrides.")
    playlist = settings.get("playlist_url") or (base and f"{base}/playlist.m3u")
    epg = settings.get("epg_url") or (base and f"{base}/epg.xml.gz")
    if not playlist or not epg:
        raise ValueError("Enter the JioTV-Go server URL or both source URLs.")
    return _http_url(playlist), _http_url(epg)


def _check_source(url, *, epg=False):
    label = "XMLTV guide" if epg else "M3U playlist"
    try:
        with requests.get(url, stream=True, timeout=(4, 10)) as response:
            if response.status_code != 200:
                raise ValueError(f"{label} returned HTTP {response.status_code}.")
            response.raw.decode_content = True
            with io.BufferedReader(response.raw) as body:
                if epg and body.peek(2).startswith(b"\x1f\x8b"):
                    with gzip.GzipFile(fileobj=body) as guide:
                        sample = guide.read(8192)
                else:
                    sample = body.read(8192)
    except (requests.RequestException, OSError, EOFError) as error:
        raise ValueError(f"Could not read the {label} from Dispatcharr.") from error
    if epg:
        valid = bool(XMLTV_ROOT.search(sample))
    else:
        valid = sample.lstrip(b"\xef\xbb\xbf \t\r\n").startswith(b"#EXTM3U")
    if not valid:
        raise ValueError(f"The {label} URL did not return the expected format.")


def _ensure_source(model, url_field, url, type_field, source_type):
    source, created = model.objects.select_for_update().get_or_create(
        name=SOURCE_NAME,
        defaults={
            url_field: url,
            type_field: source_type,
            "custom_properties": {OWNER_KEY: True},
        },
    )
    properties = source.custom_properties or {}
    if (
        not source.is_active
        or getattr(source, type_field) != source_type
        or getattr(source, "file_path", None)
    ):
        raise ValueError("A disabled or incompatible source named JioTV-Go already exists.")
    if not created and getattr(source, url_field) != url:
        if not isinstance(properties, dict) or not properties.get(OWNER_KEY):
            raise ValueError("A different source named JioTV-Go already exists. Rename it first.")
        setattr(source, url_field, url)
        source.save(update_fields=[url_field])
    return source.pk


def _sync_sources(playlist, epg):
    from apps.epg.models import EPGSource
    from apps.epg.tasks import refresh_epg_data
    from apps.m3u.models import M3UAccount
    from apps.m3u.tasks import refresh_single_m3u_account

    with transaction.atomic():
        playlist_id = _ensure_source(M3UAccount, "server_url", playlist, "account_type", "STD")
        epg_id = _ensure_source(EPGSource, "url", epg, "source_type", "xmltv")
    refresh_single_m3u_account.delay(playlist_id)
    refresh_epg_data.delay(epg_id, force=True)


class Plugin:
    def __init__(self):
        manifest = json.loads(Path(__file__).with_name("plugin.json").read_text(encoding="utf-8"))
        for attribute in ("name", "version", "description", "author", "fields", "actions"):
            setattr(self, attribute, manifest[attribute])

    def run(self, action, params=None, context=None):
        if action not in ("test", "sync"):
            return {"status": "error", "message": "Unknown JioTV-Go action."}
        try:
            playlist, epg = _source_urls((context or {}).get("settings") or {})
            _check_source(playlist)
            _check_source(epg, epg=True)
            if action == "sync":
                _sync_sources(playlist, epg)
        except ValueError as error:
            return {"status": "error", "message": str(error)}
        if action == "test":
            message = "Dispatcharr can read the JioTV-Go playlist and XMLTV guide."
        else:
            message = "Sources saved and refreshes queued. Check M3U & EPG Manager for progress."
        return {"status": "ok", "message": message}

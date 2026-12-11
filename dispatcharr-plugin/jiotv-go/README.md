# JioTV-Go Integration for Dispatcharr

Upload the ZIP in Dispatcharr's Plugins screen and enable it. There is no URL field to fill in. Dispatcharr and JioTV-Go need to share a Docker network where JioTV-Go has the service name or network alias `jiotv-go`. Keep JioTV-Go running, signed in, and configured with EPG enabled.

Run **Test connection**, then **Set up and refresh**. Both sources appear as JioTV-Go in M3U & EPG Manager. Existing sources created by version 0.1 are updated when you run setup again. If your backend uses a different hostname or port, set `DISPATCHARR_JIOTV_GO_URL` in the Dispatcharr service environment.

## Web shortcut

To open JioTV-Go from `https://livetv.nithingowda.duckdns.org/jiotv`, add this exact-match location to the site's existing HTTPS server block in your external Nginx reverse proxy. Replace the destination if your JioTV-Go hostname changes.

```nginx
location = /jiotv {
    return 302 https://jiotv.nithingowda.duckdns.org/;
}
```

This shortcut redirects the browser to the existing JioTV-Go web app. The plugin uses the private Docker connection for M3U and XMLTV imports. For archive playback, keep your existing M3U Timeshift plugin enabled or use catch-up support in your Dispatcharr build.

To rebuild the install ZIP, run this from the `dispatcharr-plugin` directory.

    python3 -m zipfile -c JioTV-Go-Dispatcharr-v0.2.0.zip jiotv-go

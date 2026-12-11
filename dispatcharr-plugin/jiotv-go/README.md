# JioTV-Go Integration for Dispatcharr

Install the plugin ZIP in Dispatcharr's Plugins screen and enable it. In its settings, enter the JioTV-Go base URL reachable from Dispatcharr. The default endpoints are /playlist.m3u and /epg.xml.gz. Enter full override URLs if your deployment uses different endpoints.

On a shared Docker network, use http://jiotv-go:5001 if your JioTV-Go service is named jiotv-go. Otherwise, use the Raspberry Pi's reachable LAN address and published port, or your existing HTTPS hostname. Keep JioTV-Go running, signed in, and configured with EPG enabled.

Save settings, run Test connection, then run Set up and refresh. Both sources appear as JioTV-Go in M3U & EPG Manager. Check the refresh statuses and create or map channels and their guide entries in Dispatcharr.

The plugin passes the original playlist to Dispatcharr's importer. For catch-up, enable your existing M3U Timeshift plugin and its Scan after M3U refresh setting, or use catch-up support in your Dispatcharr build. Playback and exported catch-up attributes depend on your Dispatcharr build and player.

To build the install ZIP from a checkout, run this from the plugin's parent directory (`dispatcharr-plugin`).

    python3 -m zipfile -c JioTV-Go-Dispatcharr-v0.1.0.zip jiotv-go

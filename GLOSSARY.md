# Pictureframe

A Go server that proxies a configured Immich album, picks the next asset to display, and renders it full-screen as a kiosk-style slideshow.

## Language

**Capture date**:
The calendar date a photo was taken, as shown to the viewer. Derived from the asset's `TakenAt` timestamp (itself parsed from Immich's `fileCreatedAt`, a UTC instant — not Immich's separate `localDateTime` field). Because of this, a photo taken late at night in a timezone behind UTC may display under the following day.
_Avoid_: Taken date, file date, timestamp

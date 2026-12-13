# Cinr for Samsung TVs

Live TV from your CINR server, for Samsung sets from 2019 (Tizen 5.0) onwards.
It pairs with a QR code or short code, lists your channels with what is on, and
plays them.

**Not yet tried on a real TV.** It is tested in a desktop browser with a
pretend player, which cannot show how a set plays video.

## Put it on your TV

Samsung TVs only run apps signed for them, so you build it once on a computer
on the same network as the TV.

1. Install [Tizen Studio](https://developer.samsung.com/smarttv/develop/getting-started/setting-up-sdk/installing-tv-sdk.html)
   with the **TV Extensions** and **Samsung Certificate Extension** packages.
2. On the TV, open **Apps**, type `12345`, turn **Developer mode** on, enter your
   computer's IP address and restart the TV.
3. In Tizen Studio's **Device Manager**, connect to the TV.
4. In **Certificate Manager**, make a **Samsung** certificate profile that
   includes the TV. Keep the certificate: updates must use the same one.
5. Build, sign and install:

```sh
cd tv
npm ci
npm run build
tizen package -t wgt -s YourProfile -- dist
tizen install -n Cinr.wgt -t YourTvName -- dist
tizen run -p CinrTv0001.Cinr -t YourTvName
```

Open the app, type your server's address (for example `192.168.1.10:18080`),
then scan the code with your phone and approve the TV.

## Remote

| Button | Does |
| --- | --- |
| Arrows | Move. In the player, up and down change channel. |
| OK | Watch. Hold it on a channel to add or remove a favourite. |
| Channel up and down | Change channel, or jump a page in the list. |
| Back | Go back one step. |

If a stream will not start or stalls, the app tries the channel's other
versions. **Quality** in the player picks which one it tries first.

## Work on it

```sh
npm test   # type check, build, and tests in a headless browser
```

`CHROMIUM_PATH` points the tests at an installed Chromium. The build targets
Chromium 63, which changes syntax only: see `test/logic.test.mjs` for the
missing features to keep out. Licences are in `app/THIRD-PARTY-NOTICES.txt`.

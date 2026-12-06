# WhatsApp MCP Local

The local version of WhatsApp MCP: a desktop app (and a command line) that runs on the person's
own computer, over wacli. It is a rewrite from scratch, not a "v2" of the server version
(`BrOrlandi/whatsapp-mcp-server`, Evolution API on a VPS), which is being retired in favour of this one;
its migration guide lives in that repository. In 1 to 2 months this repository takes the
`BrOrlandi/whatsapp-mcp` name (the server one was renamed on 2026-11-17).
Nothing keeps the old "v2" name: the command line's folder is `~/.whatsapp-mcp`, its service
`com.brorlandi.whatsapp-mcp` (`whatsapp-mcp.service` on Linux).

## Site

`site/` is the static landing page at https://whatsappmcp.com.br, served by the Cloudflare
Worker `whatsapp-mcp-site` (`cloudflare/`, on Bruno's personal Cloudflare account, where the
domain's DNS lives; registered at GoDaddy). The Worker answers the apex and `www` through zone
routes (the DNS records are proxied, orange cloud); `www` is a 308 to the apex that keeps the
path, and `worker.js` reproduces `site/vercel.json` (clean URLs, no trailing slash, the cache
headers, `/changelog`). A push to `main` that changes `site/` or `cloudflare/` publishes it through
`.github/workflows/site.yml` (also runnable by hand with `gh workflow run site.yml`; secrets
`CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID`). The old address,
`whatsapp-mcp.brorlandi.xyz`, is a 308 domain redirect on the Vercel project `whatsapp-mcp-site`
to `https://whatsappmcp.com.br`, keeping the path and query (the apex is attached to that project
only as the redirect's target, which Vercel requires; it shows as misconfigured there, and its
traffic never reaches Vercel). The project (Root Directory `site`, built by Vercel on its own
from `main`) still serves the site at `whatsapp-mcp-site.vercel.app`, which
`scripts/site-compare.sh` checks the Worker against. The site covers both versions: the downloads point at this repository's latest release by the fixed asset names, and
`/servidor` is a separate page for the server project, whose links all point at
`BrOrlandi/whatsapp-mcp-server`.

`/changelog` is a temporary redirect (`site/vercel.json`, mirrored in `cloudflare/worker.js`) to
this repository's GitHub releases (one address for every version, no route per version). The apps and the site link only to
them (`brand.ChangelogURL`), never to the releases page, so a rename of the repository changes
just those redirects. The updater's API and downloads still go to GitHub directly.

The "Veja como funciona" video on the home page (autoplays muted, with a button for the sound)
lives in `site/assets/video/`. Its source, a Remotion project, is kept out of the repository, in
the ignored `video/` folder on Bruno's Mac (`video/README.md` explains it; `npm run render --
curto --site` there puts a new cut on the page, and `curto-es`/`curto-en` the Spanish and English
ones: the three languages are one project, with the words on screen in `video/src/i18n.ts`). It shows the app's screens and names its
features, so a change to the setup flow or the tools may call for a new cut. The voice, for any
video of the project: Gemini TTS, model `gemini-3.1-flash-tts-preview`, voice `Achernar`, each
line prefixed with "Say in a soft, calm and warm voice, as a Brazilian Portuguese video narrator,
at a natural pace:", sped up 1.4x with ffmpeg's `atempo`.

The video comes in Portuguese, Spanish and English, with the same voice: `como-funciona.mp4`,
`como-funciona-es.mp4` and `como-funciona-en.mp4` (and their `.jpg` posters) in
`site/assets/video/`, each listed in `videoCuts` in `site/assets/site.js`. Each home page plays
its own language's cut, and buttons below the video switch cuts, keeping the moment and whether
it was playing. A new cut replaces its files; a cut in another language needs its files, a line
in `videoCuts`, and that page's `<video>` pointing at it. List a cut only once its files are in
the repository.

## wacli version

The app ships one wacli, pinned in `build/wacli.env` (the version and the sha256 of each system,
from that release's `checksums.txt`); it is what talks to WhatsApp, through whatsmeow. Bruno
watches the releases of `openclaw/wacli` on GitHub. When building a feature or changing the
code, check whether a newer wacli is out:

```sh
. build/wacli.env; echo "pinned v$WACLI_VERSION, latest $(gh release view -R openclaw/wacli --json tagName -q .tagName)"
```

If it is newer, read its release notes and tell Bruno. Every new wacli release is shipped as its
own patch release of the app that only bumps the wacli pin (after the checks below), and
every release note names the wacli version. Before bumping, run the tests and check the Status
tab and the chat previews: the database schema can change between versions
(`docs/dependencias.md#wacli`). A bump changes `build/wacli.env` and, in the same commit, the
`WACLI_VERSION` and `WACLI_SHA256_*` lines of `install.sh` (the command-line installer installs
that same wacli and checks its sha256); `TestInstallShPinsTheWacliOfTheRelease`
(`cmd/whatsapp-mcp/pins_test.go`) fails when they differ.

The Go every release is built with is pinned the same way, in `build/go.env`: `scripts/release.sh`
builds with exactly that one (`GOTOOLCHAIN`) and refuses a binary made with another, and the
`GO_VERSION` defaults of `build/docker/Dockerfile` and `build/linux/Dockerfile` must match it (also
enforced in `pins_test.go`). Moving Go on is a change in those three files.

## Release & Changelog

Structured convention: `.claude/release.json` (read by the `release` skill). Process:
`docs/desenvolvimento.md#publicar`.

- **One release unit**: the desktop app and the command line ship together. The version is the
  git tag (`vX.Y.Z`, annotated); builds stamp it with `-X main.version` (`VERSION=X.Y.Z` in the
  `scripts/build-*.sh`), so there is no version file to bump.
- **Changelog**: `CHANGELOG.md`, Keep a Changelog, pt-BR, written for users. Each entry names the
  wacli version inside the app (`build/wacli.env`). The GitHub release body is that entry plus
  the first-run caveats (Windows SmartScreen, `chmod +x` for the AppImage).
- **Publish**: always by hand, on Bruno's Mac; CI only runs the tests, and there is no release
  workflow to bring back. `scripts/release.sh X.Y.Z` builds the tag into `dist/vX.Y.Z/` (the
  signed and notarised `.dmg`, the Windows installer and the Linux AppImage and `.deb` in Docker,
  the command line, `checksums.txt`); then push `main` and the tag, and `gh release create
  --latest` with those files. The Windows installer is not signed, by decision. Asset names are
  fixed (`WhatsApp-MCP.dmg`, `WhatsApp-MCP-Setup.exe`, `WhatsApp-MCP-<arch>.AppImage`): the app's
  updater looks them up, so they never change. Next to them `release.sh` puts a copy of each with
  the version before the extension (`WhatsApp-MCP-X.Y.Z.dmg`, `WhatsApp-MCP-Setup-X.Y.Z.exe`,
  `WhatsApp-MCP-<arch>-X.Y.Z.AppImage`, same bytes, also in `checksums.txt`), which is what the
  site hands out, so a downloaded file says its version. The transcription programs ship in separate `sidecars-N` releases,
  never marked latest, pinned in `internal/sidecar/manifest.json`.
- **Landing page downloads**: every release must reach the download page
  (https://whatsappmcp.com.br/download), which is where the README's download button
  goes, never to a GitHub release. Its buttons point at `releases/latest/download/<fixed name>`,
  and `site/assets/site.js` reads the latest release from the GitHub API for the version, the
  sizes, the `.deb` links (their names carry the version) and the versioned copies, which replace
  the fixed-name links when the release has them (the fixed name is the fallback). After publishing, open the page and
  check that every system offers the new version. If a release adds, renames or removes an asset,
  update the links and `data-asset` patterns in `site/download/index.html` and redeploy the site.
- Bump from conventional commits (breaking → major, `feat` → minor, otherwise patch), confirmed
  with the user; while the version is 0.x, minor marks a release with new features.

## Integration tests

`scripts/integration.sh` runs before every release, on the test Mac: it builds this checkout,
installs it there and runs `integration/` (`go test -tags integration`) against the real app and
WhatsApp, covering the panel, the API, every MCP tool, the webhooks, the bridge and a restart.
Only publish with it green. A new MCP tool must be added to `expectedTools` and tested there.
Its settings (`TEST_MAC`, `WMCP_TO`…) live in the ignored `.env.integration`.
`docs/testes-integracao.md` has it and the end-to-end scripts with the real AI tools (Claude
Desktop on Windows in a VMPal VM, and on the test Mac over SSH), which run only when Bruno asks.
The repository is public: never write his addresses, IPs, numbers or user names there; the doc
uses `TEST_MAC` and `VM` placeholders.

The server mode has its own step, run locally with Docker and no WhatsApp account:
`go test -tags integration_server -count=1 ./integration/` builds the image and drives sign-in,
a key, OAuth and a tool call through the public listener. `scripts/release.sh` also builds the
Docker image (amd64 and arm64; the scripts read its name from `compose.yml`) into the local
store, never pushing it; `scripts/push-image.sh X.Y.Z` publishes it as a separate step.

## Panel interface

Before changing any panel screen (`internal/panel/templates.go`, `style.go`, `assets/*.js`), read
`docs/interface.md`: the owner's design rules, the classes to reuse, a checklist, and what the code
does not follow yet. The rules that matter most:

- Plain language for a non-technical person; technical detail goes in a `(?)` tooltip (`tip`).
- Never name wacli or another internal part to the user; an error says what happened and what to
  click next, an unknown one is generic and the raw text goes only to the log.
- Say the good news ("Você já tem a versão mais recente."); every string in pt-BR, es and en.
- No blue: gold (`--accent`) for notices, green for positive states, red only for errors and
  destructive actions; readable in light, dark and at phone width.
- A card: the main fact and at most one main action on top, one status line below, and anything
  needing attention in a separate green box that holds all of it (`update-found`).
- Adding and editing share one modal; no inline forms in cards; Escape, × and Cancelar close it and
  focus returns; delete is a red button inside the edit modal, with a confirmation.
- Rows say their configuration in words; never a row of identical buttons (switch for on/off, one
  outlined main action, quiet occasional ones); a filled button only finishes a flow.
- Changing a setting must not make the page jump; check every screen on the desktop app and the
  server version.

## Git workflow

<!-- claude-skill:commit default-branch-policy=direct -->

Work lands directly on the default branch. Commit to it without asking for confirmation, and do not
propose creating a feature branch first.

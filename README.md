# Finglish for Mattermost

A server-only Go plugin. The sender writes normally, with no prefix. A reader reacts to the message with 🌐, and the bot adds a Persian-script version in the same thread. The source message and reaction stay unchanged. No custom emoji or browser extension is needed. Conversion is local by default; an optional API mode is below.

    Sender:  Salam, khoobi?
    Reader:  reacts with 🌐 (globe_with_meridians)
    Bot:     نسخهٔ فارسی:

             سلام, خوبی؟

## Install or upgrade

The bundle targets **self-hosted Mattermost 10.11 or later on Linux (amd64 or arm64)**. The architecture is that of the server, not your Mac. Test on a non-production server or review the default scope before enabling on an existing deployment.

1. As a system admin, open **System Console → Plugins → Plugin Management**, upload **mattermost-finglish-0.5.0.tar.gz**, and enable Finglish. For an upgrade, replace the existing Finglish plugin with the new bundle (same plugin ID), then check the settings. If uploads are disabled, [see the official guide](https://docs.mattermost.com/developers/integrate/plugins/components/server/hello-world).
2. In **System Console → Plugins → Finglish**, review the settings:

   | Setting | Default | What it controls |
   | --- | --- | --- |
   | **All authors** | On | Turn off to require the configured **User ID**. |
   | **All channels with the bot** | On | Turn off to require the configured **Channel ID**. |
   | **Allow public channels**, **Allow private channels**, **Allow direct messages**, **Allow group messages** | All on | Turn any type off to exclude it in either channel scope. |
   | **Trigger Emoji** | `globe_with_meridians` (🌐) | Use a Mattermost emoji name or shortcode such as `:eyes:`. |

   **Upgrade note:** With the broad defaults enabled, any old author and channel IDs are ignored. Turn off the corresponding scope toggle to restore each restriction. Use 26-character Mattermost IDs, not names. Save settings to apply them without rebuilding.

3. Add **@finglish-transliterator** to a public/private channel or start a DM/group message that includes it. The plugin never adds the bot itself. A one-to-one DM between two people is not visible to the bot and cannot be converted. Mattermost starts a new group conversation when participants change; it does not add or remove members in place.
4. Post `Salam, khoobi?` and react with 🌐 from a different account in ordinary and group channels. In a one-to-one DM with the bot, you can react to your own post. Expect one threaded reply. In a conversation without the bot, expect none. No `fa:` or custom emoji is required.

## Optional third-party API

The default is **Built-in (local)**. To enable an API in **System Console → Plugins → Finglish**, choose **Third-party API** and set the **API endpoint**. API mode covers all eligible **public and private channels** by default. **Direct messages** and **group messages** default to local conversion; opt them into the API separately if you want. The general bot-membership, channel scope, author scope and reaction rules still apply. There is no additional API Channel ID setting.

Before enabling API mode, make sure users in the enabled conversation types agree to sending their eligible message text to the provider. No cookies, user IDs, channel IDs or post IDs are sent. Posts with links, email, mentions or unsupported markup stay local. Plain text can still contain sensitive information.

The endpoint must accept a URL-encoded POST with `pinglish` and `action=convert` and return UTF-8 plain text or Syavash-style HTML. A missing `lang` query parameter defaults to `fa`. HTTPS is preferred; the provided Syavash endpoint only responded to HTTP in the sample test. To use it, explicitly enable **Allow insecure HTTP**. Eligible text from every API-enabled conversation type then travels unencrypted. The plugin doesn't follow redirects and limits each call to four seconds.

When the API is off for a conversation type, misconfigured, skipped for safety, or fails, the bot posts one explanation in the same thread and includes a built-in conversion if it recognizes any words. If it cannot convert the text, the reply says so. Each source gets at most one bot reply, including fallback notices; use a fresh source post after fixing settings.

### Built-in dictionary

The MIT-licensed dictionary from [elektito/finglish](https://github.com/elektito/finglish) is embedded from `internal/finglish/upstream/f2p-dict.txt`. The plugin's own `internal/finglish/words.go` entries take precedence. Common English spellings such as `you` and `check` are not converted just because the imported dictionary contains them. The Python candidate generator and positional rules are intentionally not ported: they require a separate frequency corpus and broader algorithm changes. See the vendored MIT license and notice.

## Develop

Requires Go 1.23 or newer, Make, and tar.

    make check
    go run ./cmd/finglish 'Salam, khoobi?'
    make bundle

The Linux bundle is written to `dist/mattermost-finglish-0.5.0.tar.gz`. Run `make smoke` on Linux with Unix socket access to exercise the bundled plugin using Mattermost’s plugin RPC and a mock API. It is not a live Mattermost server test.

- Conversion is dictionary-based: edit `internal/finglish/words.go` and add tests for your common spellings. Unknown words, punctuation, links and emails remain unchanged; mentions are made non-notifying in the bot reply. Messages with backticks or square brackets, or more than 1,500 characters, are skipped.
- Each source post is claimed once in Mattermost's plugin key-value store, even if multiple readers react together. A known posting failure releases the claim so a new reaction can retry. A process exit after claiming and before posting can leave a claim with no reply. The translator stores no copy of the message outside Mattermost.
- The reply is shared with everyone who can see the thread. The same reaction on an existing thread reply adds the result to that thread, linking to the source message. Removing a reaction, editing the source, or deleting it does not remove the bot reply. Remove the bot from an ordinary channel or disable that conversation type to stop new replies. Existing replies stay visible.

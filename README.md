# Sa Pa backpacker with dreads, batik t-shirt and rice hat

*Email client based on Himalaya and Bubble Tea*

<img src="assets/mascot.svg" width="320" alt="Pixel art of a winking, sunburnt backpacker with big blond dreadlocks, a beard, a batik t-shirt and a small rice hat, holding a letter">

The command is `sapa`.

A keyboard-driven terminal mail client with a Gnus-style group buffer, threaded
summary and article pane. Himalaya handles accounts, mailbox access and delivery.

## Installing

With Nix, the flake supplies a tested Himalaya and, on Linux, WebKitGTK for
HTML mail. It uses its own Himalaya even if you have another on your PATH.

```sh
nix run github:kek/sapa               # try it
nix profile install github:kek/sapa   # install it
```

In a NixOS flake, add `sapa.url = "github:kek/sapa";` to your inputs and
`inputs.sapa.packages.${pkgs.stdenv.hostPlatform.system}.default` to
`environment.systemPackages`. This requires passing `inputs` to your modules
through `specialArgs`.

Without Nix, build with Go 1.26 or newer and have
Himalaya 3 on your PATH. Tested with Himalaya 3.0.0; older versions do not work.
To set up an account, start from Himalaya's
[sample configuration](https://github.com/pimalaya/himalaya/blob/v3.0.0/config.sample.toml).

```sh
git clone https://github.com/kek/sapa.git
cd sapa
go build -o sapa .
./sapa
./sapa -a work -s 50
./sapa -c ~/.config/himalaya/config.toml
```

For development, `nix develop` opens a shell with Go and Himalaya.

The interface respects `NO_COLOR`. If your shell sets it, run `env -u NO_COLOR ./sapa` for the color theme.

## Startup and refresh

A splash screen covers the first mail check. Press any key to skip it.

sapa continues where you left off: the same account, folder, search and selected
message, with the message open if it was. Quitting with several presses of **q**
counts as leaving from where you pressed the first one. Use `-a` to start in
another account. The place is saved on exit under `~/.local/state/sapa/`, or
`$XDG_STATE_HOME/sapa/` if set. It holds message IDs and the search, but no mail.

sapa keeps Himalaya running in the background, so it logs in to the server
once rather than for every command. It uses separate sessions for what you
are waiting for, for fetching ahead and for unread counts, so none of them
waits behind another. After three quiet minutes a session logs in again on
its next command, in case the server dropped the connection. Sending,
drafts and the raw source still start Himalaya for each command.

You can open folders while sapa fetches unread counts in the background.
On IMAP this avoids waiting for a separate count request per folder.
Reopening a folder shows its first page from memory at once. If that page is
over a minute old, or mail has moved since, sapa updates it quietly while you
work. All-mail and unread views are kept separately, up to eight pages in
total. Press **g** for fresh results.

sapa fetches the messages around the cursor in the background, so opening the
next one is usually immediate. Fetching ahead does not mark them read. Messages
over 1 MB are fetched only when you open them. The last 64 messages stay in
memory and are never cached on disk.

## Reading

Press **Enter** on a group to see all messages or **Space** to see unread
messages. The number beside a group is its unread count. A question mark means
the backend didn't supply it. Use **l** to hide groups with zero unread and
**L** to show all groups.

In the summary, **Space** opens the selected article, pages through it, then
reads the next unread article on the page. Opening a message marks it read.
The dot marks unread messages and the exclamation mark indicates a flag.

With the reading pane open, **n**, **p**, **N** and **P** open the destination
message at the top. With the pane closed, they only move the selection.
Arrow keys always move the summary cursor independently of the reader.

**f** lists all mail from the sender of the displayed or selected message. It
searches the folder that holds all mail if the server has one, as Gmail does.
Otherwise it searches the current folder only.

**Esc** leaves the results of **f** or **/** and returns to the list and message
you started from. The list shows at once as you left it, with the same page
and folded threads, and is then updated quietly. Mail you archived or moved
in the meantime is left out. If a message is open, the first **Esc** closes it. **q**
returns to the folder list. Within results, **l** switches between unread and
all matches and **L** shows all matches.

**v** expands the headers above the article and **V** shows the raw source. Both
show headers exactly as sent, without decoding. With the pane closed, they open
the selected message and mark it read. The raw view stops after 1 MB.

| Keys | Action |
| --- | --- |
| n / p | Next / previous unread group or article |
| N / P | Next / previous group or article, including read mail |
| ↑ / ↓ or Ctrl-P / Ctrl-N | Move the cursor only |
| l / L | Toggle unread and all mail / show all mail, within the current folder or search |
| Enter | Open the selected message |
| h | Open a separate HTML window; **q** or **Esc** closes it |
| H | Open the HTML window without loading images from the web |
| v / V | Show all headers / the raw source; press again for the article |
| Esc or q | Close the reading pane and stay in the summary |
| PgDn / PgUp | Page through the displayed article, or through the summary if none is open |
| b or Backspace | Page up in article |
| Tab / t | Fold a thread / switch between threaded and flat lists |
| d / u / ! | Mark read and advance / mark unread / toggle flag |
| a / A | Archive the selected message / choose the archive folder |
| B then m | Pick a mailbox and move the selected message |
| X | Move the selected message to spam |
| . / : | Mark the selected message and advance / mark all messages in the summary |
| / | Search with a Himalaya query such as `subject:invoice` or `from:alice is:unread` |
| f | Find all mail from this sender |
| Esc | With the pane closed, leave search results |
| [ / ] | Newer / older page |
| s | Switch account |
| g | Refresh current view |
| Ctrl-U / Ctrl-G | Clear / cancel prompt |
| ? | Show or hide all shortcuts |
| q | Return to groups or quit |

The bottom row shows the most useful shortcuts. **?** expands it to all of them
for the current view. They stay visible while you work and change with the
view. Press **?** or **Esc** to hide them.

## HTML reader

Press **h** in the summary to open the selected message in a
separate WebKitGTK window. When the reading pane is open, **h** shows the
displayed message without fetching it again. Opening a message from the
summary marks it read once the window loads. Plain-text mail works too.
Press **q** or **Esc** in the window to close it.

The viewer disables JavaScript and remote stylesheets. It keeps basic
formatting and inline styles; document-level stylesheets are omitted.
Images attached to the message (`cid:`) are shown. With **h**, images from
the web load too, except tracking pixels (images 2 pixels or smaller, or
hidden). Other web images, including background images, can still tell the
sender that you opened the mail. **H** opens the window without loading
anything from the web. Clicking an HTTP
or HTTPS link opens it in your default browser.

HTML viewing requires Linux, a graphical session, a cgo-enabled build and
WebKitGTK 4.1 (`libwebkit2gtk-4.1.so.0`). The terminal UI works without
WebKitGTK. Images over HTTPS also need glib-networking. The Nix package
includes both.

## Threads

The summary groups conversations by latest activity and shows parents above
their replies. **Tab** folds or unfolds a branch. An expanded branch shows
its message count, including the parent. A folded branch shows hidden replies
and their unread count. **t** switches to a flat list on the page containing
the selected message.

Threading uses Message-ID, In-Reply-To and any References supplied by the
envelope list. Replies with a shared missing parent stay together. When links
are missing, sapa also matches reply subjects such as `Re:`, `Sv:` and
`AW:` unless multiple originals match. This fallback can group unrelated
replies with the same subject.

**]** and **[** load older and newer pages (100 messages by default).
The threaded view includes related messages from pages already loaded in
the same folder and search. Refreshing clears this context. Threading does
not fetch bodies or mark messages read.

Refreshing an unread search starts at the first page.
Leave a search with **Esc**. Attachments are listed by
name. The terminal pane displays HTML-only mail as text.

## Switching accounts

Press **s** to choose another account from your Himalaya configuration. The
picker starts on an account you are not using, so with two accounts **s** and
**Enter** toggle between them. If the new account cannot be reached, you stay
in the current one. Send or discard an unfinished draft before switching.

## Moving messages

Press **B** then **m** to choose a destination. Type to filter folders, use
**↑** and **↓** to select, and press **Enter** to move or **Esc** to cancel.
The picker excludes the current folder. Moving leaves the archive preference
unchanged.

## Acting on several messages

Press **.** to mark the selected message and move to the next one. Press **.**
again on a marked message to unmark it. **:** marks every message in the
summary, or clears the marks if all are already marked. Marked messages show
a **\*** and the ribbon shows how many are marked.

While messages are marked, **d**, **u**, **!**, **a**, **X** and **B m** act on all of
them instead of on the selected message, and then clear their marks. **!**
flags them all unless all are already flagged, in which case it clears the
flags. Archiving or moving marked messages keeps the cursor in the summary,
and closes the reading pane if it shows one of them. Marks are cleared when you leave the folder.

## Archiving

Archiving, moving and marking show on screen at once, and you can carry on
while they reach the server. They reach it in the order you made them, and
anything that lists mail waits for them first. If the server refuses a
change, sapa puts the screen right: refused marks are undone, and after a
failed move the list is fetched again. The error stays on the bottom row
until you press **Esc**, since it can arrive after you have moved on.

Quitting waits for changes still on their way. Press **q** again to quit at
once. If a change fails meanwhile, sapa stays open to show it. After five
seconds sapa asks whether to quit anyway. Changes that may not have reached
the server are listed in the terminal after sapa exits, so you can check
them next time.

Press **a** on a message. The first time, type part of a folder name to filter
the list, select with the arrow keys, and press **Enter** to save the folder
and move the message. **Esc** cancels. Later presses of **a** move the selected
message directly, preserving its read status.

With the reading pane open, **a** archives the displayed message and opens
the next message in summary order, including previously read messages.
If there is no next message, the pane closes and you stay in the summary.
**Esc** or **q** closes the pane without archiving. Press **q** again to
return to the folder list.

Gmail keeps every message in All Mail, where **f** searches. There, archiving
moves the message out of the inbox and the folder you started from, and drops
it from the results. It appears again if you reload the list, since it is still
in All Mail. **B m** works the same way.

**X** moves the message to spam: the folder Himalaya reports with the junk
role, such as Junk or Spam. It works like **a**, including in the reading
pane, where it opens the next message. sapa only moves the message; any spam
filtering is up to your mail provider.

Press **A** from the group list or summary to change the destination without
moving mail. The group list marks the chosen folder with **◆ archive**.
If that folder disappears, refresh the group list with **g** and choose again.

sapa stores the folder ID locally in the user config directory under
`sapa/` (usually `~/.config/sapa/` on Linux). Choices are separate for
each account name and configuration path. Running without `-a` uses a separate
default preference.

## Writing

Use **m** for new mail, **r** to reply or **R** to reply to all. The client
opens a plain-text draft in `$VISUAL`, `$EDITOR` or `vi`. Edit To, Cc and
Subject and keep the blank line before the body. Save and exit the editor.
Type **y** and press **Enter** to send, **e** to edit again or **d** to discard.
Pressing **Enter** alone keeps one draft in memory. Resume it with **m**.
Drafts do not survive a crash or restart. After a delivery timeout, check
your sent mail before retrying.

## Tests

Run `go test -v ./...`. The integration test uses a temporary Maildir
and skips if Himalaya is absent. The send confirmation test checks that
the UI schedules delivery only after confirmation. It never sends mail.

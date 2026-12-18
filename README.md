# Sa Pa backpacker with dreads, batik t-shirt and rice hat

*Email client based on Himalaya and Bubble Tea*

```text
               /\
            .-'  '-.
         .-'        '-.
      .-'              '-.
   .-'____________________'-.
       )()|  ~    ~  |()(
       ()(|  o    -  |)()
       )()|    __    |()(
       ()( \  '--'  / )()
       )()  '.____.'  ()(
     .-()(--.|    |.--)()-.
    /  )() @  \__/  @ ()(  \
   / * o @ * o @@ o * @ o * \
  /  o|@ * o @ ** @ o * @|o  \
 (____)|* .----------. *|(____)
       |o | \      / | o|
       |@ |  '-..-'  | @|
       |* '----------' *|
```

The command is `sapa`.

A keyboard-driven terminal mail client with a Gnus-style group buffer, threaded
summary and article pane. Himalaya handles accounts, mailbox access and delivery.

The interface uses Go and Bubble Tea. Build with Go 1.26 or newer and have
Himalaya 2.x on your PATH. Tested with Himalaya 2.2.1. Run `himalaya configure`
if you need to create an account.

```sh
git clone https://github.com/kek/sapa.git
cd sapa
go build -o sapa .
./sapa
./sapa -a work -s 50
./sapa -c ~/.config/himalaya/config.toml
```

With Nix, build with `nix shell nixpkgs#go -c go build -o sapa .`.

The interface respects `NO_COLOR`. If your shell sets it, run `env -u NO_COLOR ./sapa` for the color theme.

## Startup and refresh

A splash screen covers the first mail check. Press any key to skip it.

You can open folders while sapa fetches unread counts in the background.
On IMAP this avoids waiting for a separate count request per folder.
Reopening a folder within a minute reuses its first page in memory. All-mail
and unread views are cached separately, up to eight pages in total. Message
bodies are never cached on disk. Press **g** for fresh results.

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

| Keys | Action |
| --- | --- |
| n / p | Next / previous unread group or article |
| N / P | Next / previous group or article, including read mail |
| ↑ / ↓ or Ctrl-P / Ctrl-N | Move the cursor only |
| l / L | Toggle unread and all mail / show all mail in the current folder |
| Enter | Open the selected message |
| H | Open a separate HTML window |
| Esc, q or h | Close the reading pane and stay in the summary |
| b or Backspace | Page up in article |
| Tab / t | Fold a thread / switch between threaded and flat lists |
| d / u / ! | Mark read and advance / mark unread / toggle flag |
| a / A | Archive the selected message / choose the archive folder |
| B then m | Pick a mailbox and move the selected message |
| / | Search with a Himalaya query such as `subject invoice` |
| [ / ] | Newer / older page |
| g | Refresh current view |
| Ctrl-U / Ctrl-G | Clear / cancel prompt |
| ? / q | Help / return to groups or quit |

## HTML reader

Press **H** (Shift+H) in the summary to open the selected message in a
separate WebKitGTK window. When the reading pane is open, **H** shows the
displayed message without fetching it again. Opening a message from the
summary marks it read once the window loads. Plain-text mail works too.

The viewer disables JavaScript and blocks remote images and stylesheets.
It keeps basic formatting and inline styles. Embedded attachment images
(`cid:`) and document-level stylesheets are omitted. Clicking an HTTP or
HTTPS link opens it in your default browser.

HTML viewing requires Linux, a graphical session, a cgo-enabled build and
WebKitGTK 4.1 (`libwebkit2gtk-4.1.so.0`). The terminal UI works without
WebKitGTK. On NixOS you can supply the library path at build time.

```sh
webkit=$(nix build --no-link --print-out-paths nixpkgs#webkitgtk_4_1)
nix shell nixpkgs#go nixpkgs#gcc -c go build \
  -ldflags "-X main.webkitLibrary=$webkit/lib/libwebkit2gtk-4.1.so.0" -o sapa .
```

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
Clear the search with **/**, **Ctrl-U**, **Enter**. Attachments are listed by
name. The terminal pane displays HTML-only mail as text.

## Moving messages

Press **B** then **m** to choose a destination. Type to filter folders, use
**↑** and **↓** to select, and press **Enter** to move or **Esc** to cancel.
The picker excludes the current folder. Moving leaves the archive preference
unchanged.

## Archiving

Press **a** on a message. The first time, type part of a folder name to filter
the list, select with the arrow keys, and press **Enter** to save the folder
and move the message. **Esc** cancels. Later presses of **a** move the selected
message directly, preserving its read status.

With the reading pane open, **a** archives the displayed message and opens
the next message in summary order, including previously read messages.
If there is no next message, the pane closes and you stay in the summary.
**Esc** or **q** closes the pane without archiving. Press **q** again to
return to the folder list.

Press **A** from the group list or summary to change the destination without
moving mail. The group list marks the chosen folder with **◆ archive**.
If that folder disappears, refresh the group list with **g** and choose again.

sapa stores the folder ID locally in the user config directory under
`sapa/` (usually `~/.config/sapa/` on Linux). Choices are separate for
each account name and configuration path. Running without `-a` uses a separate
default preference. Choices saved in the older `tuimail/` directory still
work until you choose a new folder.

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

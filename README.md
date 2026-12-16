# tuimail

A keyboard-driven terminal mail client with a Gnus-style group buffer, threaded
summary and article pane. Himalaya handles accounts, mailbox access and delivery.

The interface uses Go and Bubble Tea. Build with Go 1.26 or newer and have
Himalaya 2.x on your PATH. Tested with Himalaya 2.2.1. Run `himalaya configure`
if you need to create an account.

```sh
git clone https://github.com/kek/tuimail.git
cd tuimail
go build -o tuimail .
./tuimail
./tuimail -a work -s 50
./tuimail -c ~/.config/himalaya/config.toml
```

With Nix, build with `nix shell nixpkgs#go -c go build -o tuimail .`.

The interface respects `NO_COLOR`. If your shell sets it, run `env -u NO_COLOR ./tuimail` for the color theme.

## Reading

Press **Enter** on a group to see all messages or **Space** to see unread
messages. The number beside a group is its unread count. A question mark means
the backend didn't supply it. Use **l** to hide groups with zero unread and
**L** to show all groups.

In the summary, **Space** opens the selected article, pages through it, then
reads the next unread article on the page. Opening a message marks it read.
The dot marks unread messages and the exclamation mark indicates a flag.

| Keys | Action |
| --- | --- |
| n / p | Next / previous unread group or article |
| N / P or arrows | Move selection without opening |
| Enter / h | Show / hide article |
| b or Backspace | Page up in article |
| Tab / t | Fold a thread / switch between threaded and flat lists |
| d / u / ! | Mark read and advance / mark unread / toggle flag |
| a / A | Archive the selected message / choose the archive folder |
| B then m | Move selected message to a mailbox by name |
| / | Search with a Himalaya query such as `subject invoice` |
| [ / ] | Newer / older page |
| g | Refresh current view |
| Ctrl-U / Ctrl-G | Clear / cancel prompt |
| ? / q | Help / return to groups or quit |

Threading uses the Message-ID and In-Reply-To headers within each page
(default 100 messages). Refreshing an unread search starts at the first page.
Clear the search with **/**, **Ctrl-U**, **Enter**. Attachments are listed by
name. HTML-only mail is displayed as text.

## Archiving

Press **a** on a message. The first time, type part of a folder name to filter
the list, select with the arrow keys, and press **Enter** to save the folder
and move the message. **Esc** cancels. Later presses of **a** move the selected
message directly, preserving its read status.

Press **A** from the group list or summary to change the destination without
moving mail. The group list marks the chosen folder with **◆ archive**.
If that folder disappears, refresh the group list with **g** and choose again.

tuimail stores the folder ID locally in the user config directory under
`tuimail/` (usually `~/.config/tuimail/` on Linux). Choices are separate for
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

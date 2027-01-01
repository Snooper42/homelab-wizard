# Everyday tasks

What you do with the homelab once it runs: each in the app, then the same from a terminal in the homelab folder (`homelab.cmd` on Windows). New here? [The tour](<Tour.md>) shows each screen first.

## The common ones

| To… | In the app | In a terminal | More |
|---|---|---|---|
| Add an app | Home › **Find an app** › its page › **Install** | `./homelab install <app>` | [Services](<Services.md>) |
| Open an app on a phone | Home › the app's page › **Open on a phone** (a QR code) | `./homelab status` lists the addresses | [Inventory](<Inventory.md>) |
| Put right what is down | Home › **Fix it** (the plan first) | `./homelab fix` | [Troubleshooting](<Troubleshooting.md>) |
| See what went wrong in an app | Home › the app's page › **Problems** | `./homelab problems <app>` (`--copy`: the text to paste to whoever helps) | [Monitoring](<Monitoring.md#problems-in-the-logs>) |
| Read an app's log, in plain words | Home › the app's page › **Problems** › **Explain this** | `./homelab logs <app> --explain` | [Monitoring](<Monitoring.md>) |
| Update an app now, or undo an update | The app's page › **Check for an update**, or **Roll back** | `./homelab update <app>`, `./homelab rollback <app>` | [Automation](<Automation.md#nightly-updates-the-background-agent>) |
| Pause the nightly updates | Home › More… › **Pause updates** | `./homelab updates pause` (and `resume`) | [Automation](<Automation.md>) |
| See what's left after each paycheck | **Finances** in the sidebar (on a phone too, once allowed in Settings › Devices) | — | [Phone companion](<../services/system/Phone companion.md>) |
| File a download into the right library, or free space | **Library** › **Tidy up now**, or a library's tab | `./homelab media inbox --apply`, `./homelab media <library> scan` | [Library](<Tidy Up.md>) |
| Bring in apps that already run here | Home › More… › **Move apps in**: each keeps its data | `./homelab detect`, then `./homelab adopt <app>` | [Upgrading](<Upgrading.md>) |
| Back up now, or prove a restore works | Backups › **Back up now**, **Test a restore** | `./homelab backup --apply`, `./homelab restore-test --auto` | [Backups](<Backups.md>) |
| Update Homelab Wizard and the homelab | **Update now** on the line at the top of the window | `./homelab upgrade` | [Upgrading](<Upgrading.md>) |
| Let a guest in for a while | Settings › **People** › **Add a person**, with **Access ends** after a week, or on a day | `./homelab person add "Sam Lee" --email sam@example.com --apps jellyfin --until 7d` | [Pocket ID](<../services/security/Pocket ID.md>) |
| Add someone in the household | Settings › **People** › **Add a person** | `./homelab person add "Anna Smith" --email anna@example.com` | [Pocket ID](<../services/security/Pocket ID.md>) |
| Pair a phone or tablet | Settings › **Devices** › **Pair a phone**, scan the QR code with its camera, then Share › Add to Home Screen | `./homelab phone pair` | [Phone companion](<../services/system/Phone companion.md>) |
| Use a domain of your own | Settings › `HOMELAB_DOMAIN`, then the new steps on Setup | `./homelab domain setup` | [Getting Started](<Getting Started.md#later-a-domain-of-your-own>) |
| Move to a new computer | Backups › **Moving to a new machine** › **Move out…** | `./homelab move out --to <file>`, then `move in` there | [Disaster Recovery](<Disaster Recovery.md#scenario-moving-to-a-new-machine>) |
| Rebuild a lost computer from the backups | Install the app on the new one: Welcome › **Restore it from a backup** | `./homelab rebuild <backup folder>` | [Disaster Recovery](<Disaster Recovery.md#scenario-full-mac-rebuild>) |
| Print the recovery kit | Backups › **Recovery kit** | `./homelab recovery-kit` | [Disaster Recovery](<Disaster Recovery.md>) |
| Ask for help | Settings › This Mac › **Make a diagnostics report** | `./homelab report` | [Getting help](<../README.md#getting-help>) |

## Add your own app, or one to the catalog

The quick way, for any container image: **Add your own app** on Home › **Your own apps**, or

```bash
./homelab custom add wiki --image ghcr.io/requarks/wiki:2 --port 3000 --volume /wiki/data --install
```

It goes into `stacks/custom/compose.yaml` with the same metadata as the catalog, a free port, an address on your tailnet (or `https://wiki.example.com` with a domain), and its folders under `data/appdata/wiki`, which the nightly backup already covers. Like `.env`, the custom stack is yours alone: git ignores it, so `git pull` keeps working. `./homelab custom` lists your apps; `./homelab custom remove wiki` takes one out (its data stays).

To add an app to the catalog itself, with its note, bundles, and wiring, follow [Contributing](<Contributing.md#slotting-in-a-new-service>).

## More commands

Commands that change something show a plan first and ask (or need `--apply` when not in a terminal). `./homelab` alone opens a menu. Every command, how to pick apps (`@arr`, `cat:media`, `--exclude`), and `--json` for scripts: [Commands](<Commands.md>).

## Take the homelab off this machine

In the app: Settings › This Mac (*This PC*, *This machine*) › *Take the homelab off this machine* › **Take off…**. In the sheet, tick what else goes, **Review what goes…** shows the plan, and nothing happens until you type `uninstall` (`delete everything` with the last box ticked). The same from a terminal:

```bash
./homelab uninstall                    # the plan first; --apply removes the containers, images (the update undo copies and the backup's helper too), scheduled jobs, the tray icon at login, and the homelab network
./homelab uninstall --data             # ...and the apps' data, and signs this machine's homelab out of the tailnet
./homelab uninstall --folder           # ...and the whole homelab folder, .env included (print the recovery kit first)
./homelab uninstall --backups          # ...and the backups on this machine; a backup folder in a cloud drive always stays
./homelab uninstall --app              # ...and Homelab Wizard itself, with its settings and downloads
./homelab uninstall --everything-else  # ...and every other container, image, and volume in the runtime, the homelab's or not
```

Combine them as you like (`--folder --backups --app` takes everything of the homelab off). In a terminal, `--folder`, `--backups`, and `--everything-else` are typed out before anything goes.

What stays:

- **The media drive** is never touched.
- **Backups:** `--folder` alone keeps the ones inside the folder (`./backups` by default). `--backups` deletes only the backups' own files and folders; anything else on a backup drive stays.
- **A backup folder in a cloud drive** (Proton Drive, iCloud Drive, Google Drive, OneDrive, Dropbox) is never deleted: another machine's homelab may use it, and the deletion would sync.
- **The container runtime:** the last lines say how to remove it.

With a domain, `./homelab domain resolver --undo` takes back this machine's name lookups first. How `--app` goes on each system: [Host](<Host.md#taking-it-off-this-machine>).

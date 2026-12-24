---
version: 0.68.0
---

# Privacy

The Homelab app for iPhone and iPad shows and controls a homelab that runs on your own computer. Its maker runs no server, has no account for you, and receives nothing.

## The iPhone and iPad app

- **What it talks to:** the one computer you paired it with, over https, and, to see whether they answer, the addresses of the apps on that computer. No one else: no analytics, no advertising, no crash reports to the maker.
- **What it keeps on the device:** the pairing's key, in the Keychain, never synced; if you use Finances, a sealed copy to read away from home, encrypted with a key that never leaves the device and left out of backups; and small settings. Unpairing deletes the key and the copies.
- **The camera** reads the pairing code, and takes a photo of a receipt or a card when you ask. The photo goes to your computer only.
- **Face ID or Touch ID** is checked by the device. The app only learns yes or no.
- **Notifications** are shown by the device from what your computer says.
- **The sample homelab** is made up and part of the app. Looking around it sends nothing.

## The computer

What the homelab on your computer asks the internet for, what each request carries and what starts it is listed in [Security](<Security.md#what-leaves-this-computer-and-on-whose-click-november-2026>). No amount, account or password is in any of it, apart from a key you gave for a service, sent to that service.

**Ask**, the small box beside the calculator, sends your question and your categories' names to the company whose key you pasted (Claude, OpenAI or Google), never an amount, a payee or an account. What the company keeps of them is in its own terms; Google may use what is asked with a free key to improve its products. With Ollama, nothing leaves the computer.

## Questions

Open an issue on [GitHub](https://github.com/Snooper42/homelab-wizard/issues). Leave your own addresses and names out: it's public.

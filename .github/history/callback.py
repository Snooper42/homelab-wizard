import re
pat = re.compile(rb'^(Claude-Session: https://claude\.ai/code/\S+|Co-[Aa]uthored-[Bb]y: Claude[^\n]*<noreply@anthropic\.com>)[ \t]*(\n|$)', re.M)
new = pat.sub(b'', message)
if new == message:
    return message
return new.rstrip() + b'\n'

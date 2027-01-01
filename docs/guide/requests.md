# Request handling

Pick a few sites to see every request and response between your apps and them, and change them by rules. Every other site goes as it always did: it doesn't come through here and is never decrypted.

It is free on macOS, Windows and Linux. iPhone, iPad, Android and Apple TV don't have it yet.

## Turning it on

1. In Settings › Requests, add the sites to "Handle these sites": a domain such as `example.com`, which covers its subdomains too.
2. Turn on "Handle requests".
3. To see HTTPS, choose Install under Certificate. Without the certificate HTTPS passes through as it is, and only where it went can be seen.
4. Turn takeover on and use the site. Its requests appear in Activity › Requests.

Bowel blocks QUIC (UDP 443) to these sites meanwhile, and apps fall back to TCP by themselves.

### The certificate

Decrypting HTTPS takes a certificate of Bowel's own that the system trusts. It is made on this device, is different on each, and its key stays there: backups and sharing leave it out.

| System | How to install it |
| --- | --- |
| macOS | Choose Install; the system asks you to confirm |
| Windows | Choose Install; the system shows a window to confirm |
| Linux | Choose Install; the system asks for an administrator's password |

Firefox, and Chrome on Linux, keep certificate lists of their own: save the certificate with "Export the certificate" and import the file in their settings. The file doesn't hold the key.

When you no longer need it, choose "Delete the certificate": the system stops trusting it and its key is deleted.

## Looking at requests

Each row is one request: its status code, method, address, size and time. The search box takes part of an address, or `host:`, `status:`, `method:` and `rule:`, as in `status:404`.

Select a row for its details: the headers and bodies of both sides, the rules that ran, and where it went if a rule changed that. "Copy as cURL" gives a command that repeats it in a terminal, and "Make a rule from it" starts a rule for its address.

Requests are kept in memory alone and never written to disk. They are gone when Bowel quits. Of a large body only the beginning is kept.

The detail also says how long the first byte of the answer took, and how long the rest took after it. A streamed answer (SSE) is listed as its events, each with when it came; "As text" shows it as it was sent. Times are left out for a compressed stream. Rules that replace a response body leave streams as they are.

## Rewrite rules

A rule says which addresses it is for and what it does:

| What it does | The effect |
| --- | --- |
| Change a request header, change a response header | Sets it to what you write; left empty, the header is taken off |
| Replace in the request body, replace in the response body | Turns the text it finds into another, by regular expression if you like |
| Send to another address | The request goes there instead, and the app isn't told |
| Redirect the app | Answers with a 302 or another redirect, and the app goes there itself |
| Answer from here | Nothing is sent; Bowel answers with the status and content you wrote |
| Block | Nothing is sent, and the app gets an error |

- **Addresses**: `*` stands for anything, as in `https://api.example.com/v1/*`. Written `/…/`, it is a regular expression. The new address can use `$1`, `$2` for what each `*` matched.
- **Order**: every rule that matches runs, from top to bottom. Redirecting, answering and blocking end it there.
- A rule works only for the sites you picked. When its site isn't among them, a line under the rule says so.

The route groups' rules then decide by the new address which way it goes out. The exit lock still holds: when the original address belongs to a locked group, a request sent elsewhere still leaves only by that group's nodes.

## Command line and agents

```bash
bowel requests                                    # recent requests; --filter, --json
bowel requests show 42                            # one request's headers and bodies
bowel requests on                                 # turn it on; off turns it off
bowel settings set processing '{"sites":["example.com"],"rules":[]}'   # the sites and the rules
```

Agents connected to Bowel can use it too (`get_processing`, `set_processing`, `list_requests`, `get_request`). You are asked before one changes anything or reads a request whole, and its list leaves out what follows an address's `?`. In a request it reads, passwords, cookies, tokens and keys show as `••••`. An agent that needs the real values asks you for them separately, every time. Bowel goes by the names of fields and the look of keys, so a secret under an unusual name may still show.

## What it can't do

- Apps that accept only a certificate built into them stop connecting once decrypted, banking and payment apps above all. The request is marked failed and says why; take the domain off the list and the app works again.
- A decrypted site sees Bowel's TLS fingerprint, not the browser's. A site that checks for bots may ask for one more check, or refuse.
- Content over QUIC, and the messages inside WebSocket and gRPC, can't be read. The connections work as usual.
- There are no scripts.

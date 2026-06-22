#!/usr/bin/env python3
# /// script
# requires-python = ">=3.9"
# dependencies = [
#   "cloverlabs-camoufox",
# ]
# ///
r"""Authenticate against ETSI portal via Camoufox and print a Cookie header.

Usage: camoufox_login.py <username> <password>
Stdout: Cookie header string (e.g. "name1=val1; name2=val2; ...")
Stderr: Diagnostic messages

The Go tool's --browser mode calls this script and imports the result.
"""

import json
import sys
from camoufox.sync_api import Camoufox

def main():
    if len(sys.argv) != 3:
        print("Usage: camoufox_login.py <username> <password>", file=sys.stderr)
        sys.exit(1)

    username, password = sys.argv[1], sys.argv[2]

    with Camoufox(headless=True, humanize=True) as browser:
        context = browser.new_context()
        page = context.new_page()

        # Step 1: Navigate to portal (establishes session)
        print("Navigating to ETSI portal...", file=sys.stderr)
        page.goto("https://portal.etsi.org/tb.aspx?tbid=275&SubTB=275,634",
                  wait_until="networkidle")

        # Step 2: Login via the portal's own AJAX handler
        print("Posting login...", file=sys.stderr)
        result = page.evaluate("""
            async ([u, p]) => {
                const r = await fetch('/ETSIPages/LoginEOL.ashx', {
                    method: 'POST',
                    credentials: 'include',
                    headers: {'Content-type': 'application/json; charset=UTF-8'},
                    body: JSON.stringify({username: u, password: p})
                });
                return {status: r.status, body: await r.text()};
            }
        """, [username, password])

        if result["body"].strip().lower() == "failed":
            print(f"Login failed: {json.dumps(result)}", file=sys.stderr)
            sys.exit(1)

        print(f"Login OK: {json.dumps(result)}", file=sys.stderr)

        # Step 3: Navigate again (triggers full page load + iframes + cookies)
        print("Loading authenticated page...", file=sys.stderr)
        page.goto("https://portal.etsi.org/tb.aspx?tbid=275&SubTB=275,634",
                  wait_until="networkidle")

        # Step 4: Verify authentication
        auth = page.evaluate("""
            async () => {
                const r = await fetch('/webservices/Rest/Meetings.svc/IsLoggedIn',
                    {credentials: 'include'});
                return await r.text();
            }
        """)
        print(f"IsLoggedIn: {auth.strip()}", file=sys.stderr)

        if auth.strip() != "true":
            print("ERROR: Session not authenticated after login!", file=sys.stderr)
            sys.exit(1)

        # Step 5: Extract ALL cookies including HttpOnly
        cookies = context.cookies()
        cookie_header = "; ".join(f"{c['name']}={c['value']}" for c in cookies)

        # Print cookie details to stderr
        print(f"\nExtracted {len(cookies)} cookies:", file=sys.stderr)
        for c in cookies:
            flags = []
            if c.get('httpOnly'):
                flags.append('HttpOnly')
            if c.get('secure'):
                flags.append('Secure')
            flag_str = f" [{', '.join(flags)}]" if flags else ""
            val = c['value'][:30] + '...' if len(c['value']) > 30 else c['value']
            print(f"  {c['name']}={val}{flag_str}", file=sys.stderr)

        # Output ONLY the cookie header to stdout
        print(cookie_header)


if __name__ == "__main__":
    main()

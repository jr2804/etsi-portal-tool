#!/usr/bin/env python3
# /// script
# requires-python = ">=3.9"
# dependencies = [
#   "cloverlabs-camoufox",
# ]
# ///
"""Capture the exact GetMeetings request body using Camoufox route interception."""

import asyncio
import json
import tempfile
from pathlib import Path

from camoufox import Camoufox

_OUT = Path(tempfile.gettempdir())
PAYLOAD_PATH = _OUT / "meetings_payload.json"
REQUEST_BODY_PATH = _OUT / "meetings_request_body.bin"


async def main():
    captured = {"request_body": None, "response_preview": None}
    
    print("Starting Camoufox...")
    async with Camoufox(
        headless=True,
        humanize=False,
        geoip=False,
        viewport={"width": 1280, "height": 720},
    ) as browser:
        page = await browser.new_page()
        
        async def handle_route(route, request):
            url = request.url
            if "GetMeetings" in url and request.method == "POST":
                body = request.post_data
                headers = dict(request.headers)
                
                print(f"\n{'='*60}")
                print(f"INTERCEPTED GetMeetings request!")
                print(f"{'='*60}")
                print(f"URL: {url}")
                print(f"Body: {body}")
                print(f"Headers:")
                for k, v in sorted(headers.items()):
                    print(f"  {k}: {v}")
                
                captured["request_body"] = body
                captured["headers"] = headers
                
                # Send request and capture response
                response = await route.fetch()
                resp_body = await response.text()
                captured["response_status"] = response.status
                captured["response_body_preview"] = resp_body[:3000]
                
                print(f"\nResponse status: {response.status}")
                print(f"Response length: {len(resp_body)}")
                print(f"Response preview: {resp_body[:1000]}")
                
                # Save to file immediately
                with open(PAYLOAD_PATH, "w") as f:
                    json.dump(captured, f, indent=2, default=str)
                
                # Also save just the body
                if body:
                    with open(REQUEST_BODY_PATH, "wb") as f:
                        f.write(body.encode() if isinstance(body, str) else body)
                
                print(f"\nSaved to {PAYLOAD_PATH}")
                
                return response
            else:
                return await route.fetch()
        
        # Route ALL requests first
        await page.route("**/*", handle_route)
        
        print("Navigating to STQ meetings page...")
        try:
            await page.goto(
                "https://portal.etsi.org/tb.aspx?tbid=275&SubTB=275,634#/meetings",
                wait_until="networkidle",
                timeout=45000,
            )
        except Exception as e:
            print(f"Navigation timeout or error: {e}")
        
        # Wait for async requests to complete
        await asyncio.sleep(5)
        
        print(f"\nPage title: {await page.title()}")
        
        # Print all network requests for reference
        print(f"\nAll network requests involving Meetings.svc:")
        for entry in await page.evaluate("""() => {
            return window.performance.getEntriesByType('resource')
                .filter(r => r.name.includes('Meetings.svc'))
                .map(r => ({name: r.name, status: r.responseStatus, size: r.transferSize}));
        }"""):
            print(f"  {entry}")
        
        if captured["request_body"]:
            print(f"\n✅ SUCCESS! Captured body: {captured['request_body']}")
        else:
            print(f"\n❌ No GetMeetings request was intercepted")
            # Check what iframes are present
            iframes = await page.query_selector_all("iframe")
            print(f"Found {len(iframes)} iframes:")
            for ifr in iframes:
                src = await ifr.get_attribute("src") or "none"
                print(f"  iframe: {src[:100]}")


if __name__ == "__main__":
    asyncio.run(main())

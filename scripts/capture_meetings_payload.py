#!/usr/bin/env python3
"""Capture the GetMeetings request body from ETSI portal using Camoufox."""

import asyncio
import json
import os
import sys

from camoufox import Camoufox


async def main():
    captured = {"request": None, "response": None}
    
    async with Camoufox(
        headless=False,  # Set to True once we know it works
        humanize=False,
        geoip=False,
        viewport={"width": 1280, "height": 720},
    ) as browser:
        page = await browser.new_page()
        
        # Intercept GetMeetings requests
        async def handle_request(route, request):
            url = request.url
            if "GetMeetings" in url and request.method == "POST":
                body = request.post_data
                captured["request"] = {
                    "url": url,
                    "method": request.method,
                    "headers": dict(request.headers),
                    "body": body,
                    "body_parsed": json.loads(body) if body else None,
                }
                
                response = await route.fetch()
                
                # Also capture the response
                try:
                    resp_body = await response.text()
                    captured["response"] = {
                        "status": response.status,
                        "headers": dict(response.headers),
                        "body_length": len(resp_body),
                        "body_preview": resp_body[:2000],
                    }
                except Exception:
                    pass
                
                # Print captured info immediately
                print("\n" + "=" * 60)
                print("CAPTURED GetMeetings REQUEST BODY:")
                print("=" * 60)
                print(json.dumps(captured, indent=2))
                print("=" * 60 + "\n")
                
                # Save to file
                with open("/tmp/meetings_payload.json", "w") as f:
                    json.dump(captured, f, indent=2)
                print("Saved to /tmp/meetings_payload.json")
                
                return response
            else:
                return await route.fetch()
        
        await page.route("**/GetMeetings", handle_request)
        
        # Navigate to STQ meetings page
        print("Navigating to STQ meetings page...")
        await page.goto(
            "https://portal.etsi.org/tb.aspx?tbid=275&SubTB=275,634#/meetings",
            wait_until="networkidle",
            timeout=30000,
        )
        
        # Wait a bit for SPA to load and make API calls
        print("Waiting for SPA to load...")
        await asyncio.sleep(5)
        
        # Take a screenshot for reference
        await page.screenshot(path="/tmp/meetings_page.png")
        print("Screenshot saved to /tmp/meetings_page.png")
        
        # Print page title
        print(f"Page title: {await page.title()}")
        
        # Check if we captured the payload
        if captured["request"]:
            print("\n✅ Successfully captured payload!")
        else:
            print("\n❌ No GetMeetings request captured.")
            print("Checking page for iframes...")
            
            # List all frames
            for frame in page.frames:
                print(f"  Frame: {frame.url}")
                
            # Maybe the SPA is in an iframe
            print("\nTrying to find and access the meetings iframe...")
            # Check all iframes
            iframes = await page.query_selector_all("iframe")
            print(f"Found {len(iframes)} iframes")
            
            for iframe in iframes:
                src = await iframe.get_attribute("src") or ""
                print(f"  iframe src: {src}")
        
        # Wait for user to see results
        input("\nPress Enter to close browser...")


if __name__ == "__main__":
    asyncio.run(main())

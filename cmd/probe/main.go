package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"strings"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/secretspec"
)

func main() {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	creds, err := secretspec.LoadETSI()
	if err != nil {
		log.Fatalf("resolving credentials via SecretSpec: %v "+
			"(configure secretspec.toml; env-var fallback was removed)", err)
	}
	base := "https://portal.etsi.org"

	req0, _ := http.NewRequest("GET", base+"/ETSIPages/LoginEOL.ashx", nil)
	req0.Header.Set("User-Agent", "Mozilla/5.0")
	resp0, _ := client.Do(req0)
	resp0.Body.Close()

	loginPayload := `{"username":"` + creds.Username + `","password":"` + creds.Password + `"}`
	req, _ := http.NewRequest("POST", base+"/ETSIPages/LoginEOL.ashx", strings.NewReader(loginPayload))
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Referer", base+"/ETSIPages/LoginEOL.ashx")
	resp, _ := client.Do(req)
	io.ReadAll(resp.Body)
	resp.Body.Close()

	url := "https://portal.etsi.org/Portal_WI/form1.asp?tbid=275&SubTB=275,634&Alone=1"
	req2, _ := http.NewRequest("GET", url, nil)
	req2.Header.Set("User-Agent", "Mozilla/5.0")
	resp2, _ := client.Do(req2)
	body, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	b := string(body)

	// Print the raw HTML
	fmt.Println(b)
}

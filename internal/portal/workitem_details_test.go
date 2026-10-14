package portal

import (
	"net/http"
	"strings"
	"testing"
)

// A faithful mirror of the report page's shape (checked against the live page for
// WKI_ID=78260): labels and values in the same row for Title/Scope/Supporting
// Organizations, a label row with values beneath it for the reference, status and
// rapporteur groups, cells spanning columns, labels broken over lines, and the
// "Current Status (Click to View Full Schedule)" decoration. Synthetic names keep
// real portal data out of the repository.
const workItemReportFixture = `<html><body>
  <b>Details of 'RTS/STQ-331' Work Item</b>
  <table>
    <tr>
      <td class="RowHead">&nbsp;</td>
      <td class="RowHead"><b>Work Item Reference</b></td>
      <td class="RowHead"><b>ETSI Doc.<br>Number</b></td>
      <td class="RowHead"><b>STF</b></td>
      <td class="RowHead" colspan="2"><b>Technical Body<br>in Charge</b></td>
      <td class="RowHead"><b>Standard</b></td>
    </tr>
    <tr>
      <td class="Head1">&nbsp;</td>
      <td class="Table">RTS/STQ-331</td>
      <td class="Table">TS 103 640</td>
      <td class="Table">&nbsp;</td>
      <td class="Table" colspan="2">STQ</td>
      <td class="Table">&nbsp;</td>
    </tr>
    <tr>
      <td class="RowHead">&nbsp;</td>
      <td class="RowHead"><b>Current Status (<a href="#">Click to View Full Schedule</a>)</b></td>
      <td class="RowHead"><b>Cover Date</b></td>
      <td class="RowHead"><b>Standstill</b></td>
      <td class="RowHead" colspan="2"><b>Creation Date</b></td>
    </tr>
    <tr>
      <td class="Head1">&nbsp;</td>
      <td class="Table">Start of work (2026-02-18)</td>
      <td class="Table">&nbsp;</td>
      <td class="Table">View Standstill Information</td>
      <td class="Table" colspan="2">2026-02-17</td>
    </tr>
    <tr>
      <td class="RowHead">&nbsp;</td>
      <td class="RowHead"><b>Rapporteur</b></td>
      <td class="RowHead" colspan="2"><b>Technical Officer</b></td>
      <td class="RowHead" colspan="2"><b>Harmonised Standard</b></td>
    </tr>
    <tr>
      <td class="Head1">&nbsp;</td>
      <td class="Table"><a href="#">Andre Sampleman</a></td>
      <td class="Table" colspan="2">Antoine Samplecourt</td>
      <td class="Table" colspan="2">No</td>
    </tr>
    <tr><td class="RowHead" colspan="8">&nbsp;</td></tr>
    <tr>
      <td class="Head1">Title</td>
      <td class="Table" colspan="6">Speech and multimedia Transmission Quality (STQ); Test methods for ANC<br>Adaptive ANC Test Methods and Performance Objectives</td>
    </tr>
    <tr>
      <td class="Head1">Scope and Field of Application</td>
      <td class="Table" colspan="6">This work revises TS 103 640 with additional test methods.</td>
    </tr>
    <tr>
      <td class="Head1">Supporting Organizations</td>
      <td class="Table" colspan="6">Acme Audio GmbH, Zeta Systems BVBA, Qualcomm Technologies Int</td>
    </tr>
    <tr>
      <td class="RowHead">&nbsp;</td>
      <td class="RowHead"><b>Keywords</b></td>
      <td class="RowHead"><b>Projects</b></td>
      <td class="RowHead"><b>Frequencies</b></td>
    </tr>
    <tr>
      <td class="Head1">&nbsp;</td>
      <td class="Table">Earphones<br>Ear-Worn Devices<br>Noise Cancellation</td>
      <td class="Table">Better Living with ICT</td>
      <td class="Table">&nbsp;</td>
    </tr>
  </table>
</body></html>`

func TestParseWorkItemReport(t *testing.T) {
	d, err := parseWorkItemReport([]byte(workItemReportFixture))
	if err != nil {
		t.Fatalf("parseWorkItemReport: %v", err)
	}

	if d.Reference != "RTS/STQ-331" {
		t.Errorf("Reference = %q, want RTS/STQ-331", d.Reference)
	}
	if d.Number != "TS 103 640" {
		t.Errorf("Number = %q, want TS 103 640", d.Number)
	}
	if d.TechnicalBody != "STQ" {
		t.Errorf("TechnicalBody = %q, want STQ", d.TechnicalBody)
	}
	if d.CurrentStatus != "Start of work (2026-02-18)" {
		t.Errorf("CurrentStatus = %q", d.CurrentStatus)
	}
	if d.CreationDate != "2026-02-17" {
		t.Errorf("CreationDate = %q", d.CreationDate)
	}
	// The list page renders this person surname-first; this page is the
	// given-first one, which is why the detail fetch exists (bd etsi-8bh).
	if d.Rapporteur != "Andre Sampleman" {
		t.Errorf("Rapporteur = %q, want the page's given-first rendering", d.Rapporteur)
	}
	if d.TechnicalOfficer != "Antoine Samplecourt" || d.HarmonisedStandard != "No" {
		t.Errorf("officer/harmonised = %q / %q", d.TechnicalOfficer, d.HarmonisedStandard)
	}
	if !strings.Contains(d.Title, "Adaptive ANC Test Methods") || !strings.Contains(d.Title, "Speech and multimedia") {
		t.Errorf("Title = %q, want both published title lines (the <br> kept visible)", d.Title)
	}
	if strings.Contains(d.Title, "Scope and Field") {
		t.Errorf("Title = %q, picked up a label instead of the title", d.Title)
	}
	if !strings.Contains(d.Scope, "additional test methods") {
		t.Errorf("Scope = %q", d.Scope)
	}
	if d.CurrentStatus != "Start of work (2026-02-18)" {
		t.Errorf("CurrentStatus = %q, want the value under the decorated label", d.CurrentStatus)
	}
	wantOrgs := []string{"Acme Audio GmbH", "Zeta Systems BVBA", "Qualcomm Technologies Int"}
	if len(d.SupportingOrganizations) != len(wantOrgs) {
		t.Fatalf("SupportingOrganizations = %v, want %v", d.SupportingOrganizations, wantOrgs)
	}
	for i, want := range wantOrgs {
		if d.SupportingOrganizations[i] != want {
			t.Errorf("SupportingOrganizations[%d] = %q, want %q", i, d.SupportingOrganizations[i], want)
		}
	}
	if len(d.Keywords) != 3 || d.Keywords[0] != "Earphones" || d.Keywords[2] != "Noise Cancellation" {
		t.Errorf("Keywords = %v, want the <br>-separated list split", d.Keywords)
	}
}

// An unassigned work item (no ETSI number yet) labels its document-type column
// "Type" instead of "ETSI Doc. Number". That label must be recognised, otherwise the
// same-row rule reads it as the reference's value — which is exactly what happened
// for COVIS 2-1/2-2 (WKI 75437/75438, reported from the STQ#83 build).
func TestParseWorkItemReportUnassignedNumber(t *testing.T) {
	const html = `<html><body><b>Details of 'DTS/STQ-328' Work Item</b><table>
		<tr>
			<td class="RowHead">&nbsp;</td>
			<td class="RowHead"><b>Work Item Reference</b></td>
			<td class="RowHead"><b>Type</b></td>
			<td class="RowHead"><b>STF</b></td>
			<td class="RowHead"><b>Technical Body in Charge</b></td>
		</tr>
		<tr>
			<td class="Head1">&nbsp;</td>
			<td class="Table">DTS/STQ-328</td>
			<td class="Table">TS</td>
			<td class="Table">&nbsp;</td>
			<td class="Table">STQ</td>
		</tr>
		<tr><td class="Head1">Title</td><td class="Table" colspan="4">COVIS 2-1</td></tr>
	</table></body></html>`

	d, err := parseWorkItemReport([]byte(html))
	if err != nil {
		t.Fatalf("parseWorkItemReport: %v", err)
	}
	if d.Reference != "DTS/STQ-328" {
		t.Errorf("Reference = %q, want the code, not the neighbouring label", d.Reference)
	}
	if d.Number != "" {
		t.Errorf("Number = %q, want empty while the portal assigns none", d.Number)
	}
	if d.TechnicalBody != "STQ" {
		t.Errorf("TechnicalBody = %q, want STQ", d.TechnicalBody)
	}
	if d.Title != "COVIS 2-1" {
		t.Errorf("Title = %q", d.Title)
	}
}

// A page without the label table must not produce a half-filled record.
func TestParseWorkItemReportWithoutTable(t *testing.T) {
	d, err := parseWorkItemReport([]byte("<html><body><b>Details of 'DTS/X-1' Work Item</b></body></html>"))
	if err != nil {
		t.Fatalf("parseWorkItemReport: %v", err)
	}
	if d.Reference != "DTS/X-1" {
		t.Errorf("Reference = %q, want the heading's reference", d.Reference)
	}
	if d.Rapporteur != "" || d.Title != "" {
		t.Errorf("expected empty fields, got %+v", d)
	}
}

func TestWorkItemDetailsRejectsNonNumericID(t *testing.T) {
	client := newTestPortalClient(t, http.NewServeMux())
	if _, err := client.WorkItems().WorkItemDetails("RTS/STQ-331"); err == nil {
		t.Error("expected an error for a non-numeric WKI_ID")
	}
}

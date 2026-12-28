package update

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// Read RT_MANIFEST as data. Do not launch an application, run its entry point,
// or trigger a UAC prompt on the developer's desktop.
func TestPackagedDesktopRequestsAdministrator(t *testing.T) {
	z, err := zip.OpenReader(loadArtifacts(t).zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	f, err := z.Open("SilverWolf.exe")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	name := filepath.Join(t.TempDir(), "SilverWolf.exe")
	out, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(out, f)
	if closeErr := out.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.LoadLibraryEx(name, 0, windows.LOAD_LIBRARY_AS_DATAFILE|windows.LOAD_LIBRARY_AS_IMAGE_RESOURCE)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.FreeLibrary(h)
	resource, err := windows.FindResource(h, windows.CREATEPROCESS_MANIFEST_RESOURCE_ID, windows.RT_MANIFEST)
	if err != nil {
		t.Fatal(err)
	}
	data, err := windows.LoadResourceData(h, resource)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Levels []struct {
			Level  string `xml:"level,attr"`
			Access string `xml:"uiAccess,attr"`
		} `xml:"trustInfo>security>requestedPrivileges>requestedExecutionLevel"`
	}
	if err = xml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Levels) != 1 || doc.Levels[0].Level != "requireAdministrator" || doc.Levels[0].Access != "false" {
		t.Fatalf("unexpected execution level or UI access: %+v", doc.Levels)
	}
}

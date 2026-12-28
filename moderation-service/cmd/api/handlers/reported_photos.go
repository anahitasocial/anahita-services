package handlers

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"anahita-libs/crypt"
	libs_services "anahita-libs/data/services"
	"anahita-libs/servicecalls"
	"moderation/responses"

	"github.com/labstack/echo/v4"
)

// The photos in a report (anahita-web row 250; docs/messages.md#reports),
// and the voice notes (row 256): message-service copies those of the
// messages picked, a photo medium, each sealed with a key of the report's
// own under
// servicecalls.ReportedPhotosPrefix. They stay as long as the report:
// removed when it is made again with others, when it cannot be made, and
// when its reporter is purged.

// ReportedPhotoRead is one photo of a message copied into a report.
type ReportedPhotoRead struct {
	// The case's id.
	ID int64 `param:"id"`
	// The report's id, in that case.
	ReportID int64 `param:"report_id"`
	// The message's id, in that report.
	MessageID int64 `param:"message_id"`
	// Which of its photos, from 0.
	N int `param:"n"`
}

// ReportedVoiceNoteRead is the voice note of a message copied into a
// report.
type ReportedVoiceNoteRead struct {
	// The case's id.
	ID int64 `param:"id"`
	// The report's id, in that case.
	ReportID int64 `param:"report_id"`
	// The message's id, in that report.
	MessageID int64 `param:"message_id"`
}

// copiedPhotos is where the photos and voice notes of these messages were
// copied.
func copiedPhotos(messages []servicecalls.ExcerptMessage) []string {
	paths := []string{}
	for _, m := range messages {
		for _, p := range m.Photos {
			if p.Path != "" {
				paths = append(paths, p.Path)
			}
		}
		if m.VoiceNote != nil && m.VoiceNote.Path != "" {
			paths = append(paths, m.VoiceNote.Path)
		}
	}
	return paths
}

// reportedPhotosOf is every photo the reports one person filed keep a copy
// of.
func (env *Env) reportedPhotosOf(reporterID int64) map[string]bool {
	kept := map[string]bool{}
	reports, err := env.Repos.Cases.BrowseReportsBy(reporterID)
	if err != nil {
		log.Printf("abuse report: the reports of %d: %v", reporterID, err)
		return kept
	}
	for _, report := range reports {
		for _, path := range copiedPhotos(env.openMessages(report)) {
			kept[path] = true
		}
	}
	return kept
}

// tidyReportedPhotos removes the copies one person's reports kept before,
// or that were made for a report that was not, which none of them keeps
// now.
func (env *Env) tidyReportedPhotos(reporterID int64, before map[string]bool, made []string) {
	if len(before) == 0 && len(made) == 0 {
		return
	}
	now := env.reportedPhotosOf(reporterID)
	gone := []string{}
	for path := range before {
		if !now[path] {
			gone = append(gone, path)
		}
	}
	for _, path := range made {
		if !now[path] && !before[path] {
			gone = append(gone, path)
		}
	}
	env.deleteReportedPhotos(gone)
}

// deleteReportedPhotos removes copies, only ever under their own place.
func (env *Env) deleteReportedPhotos(paths []string) {
	for _, path := range paths {
		if !strings.HasPrefix(path, servicecalls.ReportedPhotosPrefix) || strings.Contains(path, "..") {
			continue
		}
		del := libs_services.NewFileRequest().Delete
		del.Path = path
		if err := env.Srv.FilesGRPC.Delete(del); err != nil {
			log.Printf("abuse report: photo %s: %v", path, err)
		}
	}
}

// photoURLs gives each copied photo and voice note of a report's messages
// its address, at this service.
func (env *Env) photoURLs(caseID, reportID int64, messages []responses.ReportedMessage) {
	for i := range messages {
		if v := messages[i].VoiceNote; v != nil && v.Copied {
			v.URL = fmt.Sprintf("%s/abuse-reports/cases/%d/reports/%d/messages/%d/voice-note",
				env.API, caseID, reportID, messages[i].ID)
		}
		for n := range messages[i].Photos {
			if messages[i].Photos[n].Copied {
				messages[i].Photos[n].URL = fmt.Sprintf("%s/abuse-reports/cases/%d/reports/%d/messages/%d/photos/%d",
					env.API, caseID, reportID, messages[i].ID, n)
			}
		}
	}
}

// PhotoRead sends a photo copied into a report, opened, to an
// administrator who may read the case.
func (h *casesHandler) PhotoRead(c echo.Context) error {
	n, err := strconv.Atoi(c.Param("n"))
	if err != nil || n < 0 {
		return c.NoContent(http.StatusBadRequest)
	}
	mimetype := "image/jpeg"
	plain, status := h.readCopy(c, func(messages []servicecalls.ExcerptMessage, messageID int64) (string, string) {
		photo := photoIn(messages, messageID, n)
		if photo == nil {
			return "", ""
		}
		if photo.Mimetype == "image/png" {
			mimetype = photo.Mimetype
		}
		return photo.Path, photo.Key
	})
	if status != http.StatusOK {
		return c.NoContent(status)
	}
	return c.Blob(http.StatusOK, mimetype, plain)
}

// VoiceNoteRead sends the voice note copied into a report, opened, an
// M4A, to an administrator who may read the case.
func (h *casesHandler) VoiceNoteRead(c echo.Context) error {
	plain, status := h.readCopy(c, func(messages []servicecalls.ExcerptMessage, messageID int64) (string, string) {
		for _, m := range messages {
			if m.ID == messageID && m.VoiceNote != nil && m.VoiceNote.Path != "" {
				return m.VoiceNote.Path, m.VoiceNote.Key
			}
		}
		return "", ""
	})
	if status != http.StatusOK {
		return c.NoContent(status)
	}
	return c.Blob(http.StatusOK, "audio/mp4", plain)
}

// readCopy opens a copy a report keeps, for an administrator who may read
// the case: the one find names among its messages, by where it is kept
// and its sealed key. Not kept by the browser.
func (h *casesHandler) readCopy(c echo.Context, find func([]servicecalls.ExcerptMessage, int64) (string, string)) ([]byte, int) {
	if err := h.Perms.CanBrowseCases(getViewer(c)); err != nil {
		return nil, http.StatusForbidden
	}
	if h.Seal == nil {
		return nil, http.StatusNotFound
	}
	item, status := h.readCase(c)
	if item == nil {
		return nil, status
	}
	reportID, err1 := strconv.ParseInt(c.Param("report_id"), 10, 64)
	messageID, err2 := strconv.ParseInt(c.Param("message_id"), 10, 64)
	if err1 != nil || err2 != nil {
		return nil, http.StatusBadRequest
	}
	reports, err := h.Repos.Cases.BrowseReports(item.ID)
	if err != nil {
		log.Println("abuse report copy:", err)
		return nil, http.StatusInternalServerError
	}
	path, sealedKey := "", ""
	for _, report := range reports {
		if report.ID == reportID {
			path, sealedKey = find(h.openMessages(report), messageID)
		}
	}
	if path == "" {
		return nil, http.StatusNotFound
	}

	read := libs_services.NewFileRequest().Read
	read.Path = path
	file, err := h.Srv.FilesGRPC.Read(read)
	if err != nil {
		log.Printf("abuse report copy %s: %v", path, err)
		return nil, http.StatusNotFound
	}
	key, err := crypt.OpenDataKey(h.Seal, sealedKey)
	if err != nil {
		log.Printf("abuse report copy %s: %v", path, err)
		return nil, http.StatusInternalServerError
	}
	plain, err := key.Open(file.Content, servicecalls.ReportedPhotoBound(path))
	if err != nil {
		log.Printf("abuse report copy %s: %v", path, err)
		return nil, http.StatusInternalServerError
	}
	c.Response().Header().Set("Cache-Control", "private, no-store")
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	return plain, http.StatusOK
}

// photoIn is a message's photo that was copied, nil when there is none.
func photoIn(messages []servicecalls.ExcerptMessage, messageID int64, n int) *servicecalls.ExcerptPhoto {
	for _, m := range messages {
		if m.ID == messageID && n < len(m.Photos) && m.Photos[n].Path != "" {
			return &m.Photos[n]
		}
	}
	return nil
}

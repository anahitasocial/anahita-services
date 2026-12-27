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

// The photos in a report (anahita-web row 250; docs/messages.md#reports):
// message-service copies those of the messages picked, medium, each
// sealed with a key of the report's own under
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

// copiedPhotos is where the photos of these messages were copied.
func copiedPhotos(messages []servicecalls.ExcerptMessage) []string {
	paths := []string{}
	for _, m := range messages {
		for _, p := range m.Photos {
			if p.Path != "" {
				paths = append(paths, p.Path)
			}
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

// photoURLs gives each copied photo of a report's messages its address,
// at this service.
func (env *Env) photoURLs(caseID, reportID int64, messages []responses.ReportedMessage) {
	for i := range messages {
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
	if err := h.Perms.CanBrowseCases(getViewer(c)); err != nil {
		return c.NoContent(http.StatusForbidden)
	}
	if h.Seal == nil {
		return c.NoContent(http.StatusNotFound)
	}
	item, status := h.readCase(c)
	if item == nil {
		return c.NoContent(status)
	}
	reportID, err1 := strconv.ParseInt(c.Param("report_id"), 10, 64)
	messageID, err2 := strconv.ParseInt(c.Param("message_id"), 10, 64)
	n, err3 := strconv.Atoi(c.Param("n"))
	if err1 != nil || err2 != nil || err3 != nil || n < 0 {
		return c.NoContent(http.StatusBadRequest)
	}
	reports, err := h.Repos.Cases.BrowseReports(item.ID)
	if err != nil {
		log.Println("abuse report photo:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	var photo *servicecalls.ExcerptPhoto
	for _, report := range reports {
		if report.ID != reportID {
			continue
		}
		photo = photoIn(h.openMessages(report), messageID, n)
	}
	if photo == nil {
		return c.NoContent(http.StatusNotFound)
	}

	read := libs_services.NewFileRequest().Read
	read.Path = photo.Path
	file, err := h.Srv.FilesGRPC.Read(read)
	if err != nil {
		log.Printf("abuse report photo %s: %v", photo.Path, err)
		return c.NoContent(http.StatusNotFound)
	}
	key, err := crypt.OpenDataKey(h.Seal, photo.Key)
	if err != nil {
		log.Printf("abuse report photo %s: %v", photo.Path, err)
		return c.NoContent(http.StatusInternalServerError)
	}
	plain, err := key.Open(file.Content, servicecalls.ReportedPhotoBound(photo.Path))
	if err != nil {
		log.Printf("abuse report photo %s: %v", photo.Path, err)
		return c.NoContent(http.StatusInternalServerError)
	}
	c.Response().Header().Set("Cache-Control", "private, no-store")
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	mimetype := photo.Mimetype
	if mimetype != "image/png" {
		mimetype = "image/jpeg"
	}
	return c.Blob(http.StatusOK, mimetype, plain)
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


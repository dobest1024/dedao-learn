package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"dedao-learn/internal/ai"
)

// ActivityArtifact 活动与作品中心中展示的 AI 生成成品（图解 / 讲解视频）。
type ActivityArtifact struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"` // "image" | "video"
	Title       string  `json:"title"`
	TargetKey   string  `json:"targetKey,omitempty"`
	ProductEnid string  `json:"productEnid,omitempty"`
	LessonKind  string  `json:"lessonKind,omitempty"`
	LessonEnid  string  `json:"lessonEnid,omitempty"`
	URL         string  `json:"url"`
	ThumbURL    string  `json:"thumbUrl,omitempty"`
	DurationSec float64 `json:"durationSec"`
	SizeBytes   int64   `json:"sizeBytes"`
	AspectRatio string  `json:"aspectRatio,omitempty"`
	CreatedAt   int64   `json:"createdAt"`
}

// ActivityTask 活动与作品中心中展示的持久化/实时后台任务。
type ActivityTask struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	Progress    int    `json:"progress"`
	Summary     string `json:"summary"`
	TargetKey   string `json:"targetKey,omitempty"`
	ProductEnid string `json:"productEnid,omitempty"`
	LessonKind  string `json:"lessonKind,omitempty"`
	LessonEnid  string `json:"lessonEnid,omitempty"`
	AssetURL    string `json:"assetUrl,omitempty"`
	SizeBytes   int64  `json:"sizeBytes"`
	ErrorMsg    string `json:"errorMsg,omitempty"`
	Live        bool   `json:"live"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

// ActivitySnapshotResponse GET /api/activity 响应体。
type ActivitySnapshotResponse struct {
	Artifacts []ActivityArtifact `json:"artifacts"`
	Tasks     []ActivityTask     `json:"tasks"`
}

func (s *Server) registerActivityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/activity", s.handleGetActivity)
	mux.HandleFunc("DELETE /api/activity/{id}", s.handleDeleteActivity)
	mux.HandleFunc("POST /api/activity/clear", s.handleClearActivity)
}

func (s *Server) handleGetActivity(w http.ResponseWriter, _ *http.Request) {
	artifacts := s.collectActivityArtifacts()
	tasks := s.collectActivityTasks()
	writeOK(w, ActivitySnapshotResponse{
		Artifacts: artifacts,
		Tasks:     tasks,
	})
}

func (s *Server) handleDeleteActivity(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "缺少活动记录 ID")
		return
	}
	deleted, err := s.db.DeleteActivity(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "删除活动记录失败")
		return
	}
	writeOK(w, map[string]any{
		"deleted": deleted,
		"id":      id,
	})
}

func (s *Server) handleClearActivity(w http.ResponseWriter, _ *http.Request) {
	cleared, err := s.db.ClearFinishedActivities()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "清理活动历史失败")
		return
	}
	writeOK(w, map[string]any{
		"cleared": cleared,
	})
}

func parseTargetKeyRef(targetKey string) (lessonKind, lessonEnid, productEnid string) {
	parts := strings.SplitN(strings.TrimSpace(targetKey), ":", 2)
	if len(parts) != 2 {
		return "", "", ""
	}
	kind := strings.TrimSpace(parts[0])
	rest := strings.TrimSpace(parts[1])
	if rest == "" {
		return "", "", ""
	}
	switch kind {
	case "course", "odob":
		return kind, rest, ""
	case "ebook":
		bookID := rest
		if idx := strings.IndexByte(rest, ':'); idx > 0 {
			bookID = rest[:idx]
		}
		return "ebook", rest, bookID
	default:
		return "", "", ""
	}
}

func (s *Server) statAIMediaFileSize(subdir, fileNameOrURL string) int64 {
	raw := strings.TrimSpace(fileNameOrURL)
	if raw == "" {
		return 0
	}
	if idx := strings.LastIndex(raw, "/"); idx >= 0 {
		raw = raw[idx+1:]
	}
	if q := strings.IndexByte(raw, '?'); q >= 0 {
		raw = raw[:q]
	}
	name, ok := safeMediaFileName(raw)
	if !ok {
		return 0
	}
	st, err := os.Stat(filepath.Join(s.cfg.DataDir, "ai-media", subdir, name))
	if err != nil || st.IsDir() {
		return 0
	}
	return st.Size()
}

func (s *Server) collectActivityArtifacts() []ActivityArtifact {
	byKey := make(map[string]ActivityArtifact)

	addImage := func(img ai.ImageGenResult, fallbackTarget string, fallbackTS int64) {
		id := strings.TrimSpace(img.ID)
		if id == "" || strings.TrimSpace(img.URL) == "" {
			return
		}
		tKey := strings.TrimSpace(img.TargetKey)
		if tKey == "" && fallbackTarget != "" && fallbackTarget != "global" {
			tKey = fallbackTarget
		}
		title := strings.TrimSpace(img.Title)
		if title == "" {
			title = strings.TrimSpace(ai.TruncateRunes(img.Prompt, 60))
		}
		if title == "" {
			title = "AI 图解"
		}
		createdAt := img.CreatedAt
		if createdAt <= 0 {
			createdAt = fallbackTS
		}
		sizeBytes := s.statAIMediaFileSize("images", nz(img.FileName, img.URL))
		lk, le, pe := parseTargetKeyRef(tKey)
		art := ActivityArtifact{
			ID:          id,
			Kind:        "image",
			Title:       title,
			TargetKey:   tKey,
			ProductEnid: pe,
			LessonKind:  lk,
			LessonEnid:  le,
			URL:         img.URL,
			ThumbURL:    img.URL,
			DurationSec: 0,
			SizeBytes:   sizeBytes,
			AspectRatio: img.AspectRatio,
			CreatedAt:   createdAt,
		}
		dedup := "image:" + id
		if old, ok := byKey[dedup]; !ok || art.CreatedAt >= old.CreatedAt {
			byKey[dedup] = art
		}
	}

	for _, ns := range []string{aiImagesCacheNamespace, "ai_images"} {
		rows, err := s.db.ListEntityCacheByNamespace(ns, 500)
		if err != nil {
			continue
		}
		for _, row := range rows {
			trimmed := strings.TrimSpace(row.Payload)
			if trimmed == "" {
				continue
			}
			if strings.HasPrefix(trimmed, "[") {
				var list []ai.ImageGenResult
				if json.Unmarshal([]byte(trimmed), &list) == nil {
					for _, item := range list {
						addImage(item, row.CacheKey, row.UpdatedAt)
					}
				}
			} else if strings.HasPrefix(trimmed, "{") {
				var single ai.ImageGenResult
				if json.Unmarshal([]byte(trimmed), &single) == nil {
					addImage(single, row.CacheKey, row.UpdatedAt)
				}
			}
		}
	}

	videoJobs := make(map[string]ai.VideoJob)
	for _, ns := range []string{aiVideoJobCacheNS, "ai_video_job"} {
		rows, err := s.db.ListEntityCacheByNamespace(ns, 500)
		if err != nil {
			continue
		}
		for _, row := range rows {
			var job ai.VideoJob
			if json.Unmarshal([]byte(row.Payload), &job) != nil || strings.TrimSpace(job.ID) == "" {
				continue
			}
			if job.CreatedAt <= 0 {
				job.CreatedAt = row.UpdatedAt
			}
			if old, ok := videoJobs[job.ID]; !ok || job.UpdatedAt >= old.UpdatedAt {
				videoJobs[job.ID] = job
			}
		}
	}
	if s.videoMgr != nil {
		for _, job := range s.videoMgr.ListJobs("") {
			if strings.TrimSpace(job.ID) == "" {
				continue
			}
			if old, ok := videoJobs[job.ID]; !ok || job.UpdatedAt >= old.UpdatedAt {
				videoJobs[job.ID] = job
			}
		}
	}

	for _, job := range videoJobs {
		if job.Status != "done" {
			continue
		}
		mediaURL := nz(strings.TrimSpace(job.VideoURL), strings.TrimSpace(job.PreviewHTMLURL))
		if mediaURL == "" {
			mediaURL = strings.TrimSpace(job.PosterURL)
		}
		if mediaURL == "" {
			continue
		}
		title := nz(strings.TrimSpace(job.Title), nz(strings.TrimSpace(job.SourceTitle), "AI 讲解视频"))
		createdAt := job.CreatedAt
		if createdAt <= 0 {
			createdAt = job.UpdatedAt
		}
		sizeBytes := s.statAIMediaFileSize("videos", mediaURL)
		lk, le, pe := parseTargetKeyRef(job.TargetKey)
		if lk == "" && job.TargetKind != "" {
			lk = job.TargetKind
		}
		if le == "" && job.TargetID != "" {
			le = job.TargetID
		}
		byKey["video:"+job.ID] = ActivityArtifact{
			ID:          job.ID,
			Kind:        "video",
			Title:       title,
			TargetKey:   job.TargetKey,
			ProductEnid: pe,
			LessonKind:  lk,
			LessonEnid:  le,
			URL:         mediaURL,
			ThumbURL:    strings.TrimSpace(job.PosterURL),
			DurationSec: job.DurationSec,
			SizeBytes:   sizeBytes,
			AspectRatio: job.AspectRatio,
			CreatedAt:   createdAt,
		}
	}

	out := make([]ActivityArtifact, 0, len(byKey))
	for _, a := range byKey {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt == out[j].CreatedAt {
			return out[i].ID > out[j].ID
		}
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out
}

func isActiveTaskStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "queued", "running", "scripting", "voicing", "rendering", "encoding":
		return true
	default:
		return false
	}
}

func computePercent(done, total int) int {
	if total <= 0 {
		return 0
	}
	if done >= total {
		return 100
	}
	if done < 0 {
		return 0
	}
	return (done * 100) / total
}

func (s *Server) collectActivityTasks() []ActivityTask {
	byID := make(map[string]ActivityTask)
	now := s.db.Now().Unix()

	// 1. 持久化活动历史记录（activity_history）
	if recs, err := s.db.ListActivities(200); err == nil {
		for _, r := range recs {
			prog := 0
			switch strings.ToLower(strings.TrimSpace(r.Status)) {
			case "done", "completed":
				prog = 100
			}
			byID[r.ID] = ActivityTask{
				ID:          r.ID,
				Kind:        r.Kind,
				Title:       r.Title,
				Status:      r.Status,
				Progress:    prog,
				Summary:     r.Summary,
				TargetKey:   r.TargetKey,
				ProductEnid: r.ProductEnid,
				LessonKind:  r.LessonKind,
				LessonEnid:  r.LessonEnid,
				AssetURL:    r.AssetURL,
				SizeBytes:   r.SizeBytes,
				ErrorMsg:    r.ErrorMsg,
				Live:        false,
				CreatedAt:   r.CreatedAt,
				UpdatedAt:   r.UpdatedAt,
			}
		}
	}

	// 2. 实时内存任务：课程单讲后台预取（coursePrefetch）
	if s.coursePrefetch != nil {
		var cpEnid, cpStatus, cpErr string
		s.coursePrefetch.mu.Lock()
		if s.coursePrefetch.active != nil {
			cpEnid = s.coursePrefetch.active.enid
			cpStatus = s.coursePrefetch.active.status
			cpErr = s.coursePrefetch.active.errMsg
		}
		s.coursePrefetch.mu.Unlock()
		if cpEnid != "" {
			st := s.buildCoursePrefetchStatus(cpEnid)
			title := "课程文稿缓存"
			if p, err := s.db.GetProduct(cpEnid); err == nil && strings.TrimSpace(p.Title) != "" {
				title = "缓存课程：《" + p.Title + "》"
			}
			summary := fmt.Sprintf("已缓存 %d/%d 讲", st.CachedLessons, st.TotalLessons)
			status := nz(st.Status, cpStatus)
			if status == "" || status == "idle" {
				status = cpStatus
			}
			byID["live:course_prefetch:"+cpEnid] = ActivityTask{
				ID:          "live:course_prefetch:" + cpEnid,
				Kind:        "course_prefetch",
				Title:       title,
				Status:      status,
				Progress:    computePercent(st.CachedLessons, st.TotalLessons),
				Summary:     summary,
				TargetKey:   "course:" + cpEnid,
				ProductEnid: cpEnid,
				LessonKind:  "course",
				ErrorMsg:    nz(st.Error, cpErr),
				Live:        true,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
		}
	}

	// 3. 实时内存任务：电子书全书后台预取（ebookPrefetch）
	if s.prefetch != nil {
		var ebEnid, ebLayout, ebStatus, ebErr string
		var ebChapters []EbookChapter
		s.prefetch.mu.Lock()
		if s.prefetch.active != nil {
			ebEnid = s.prefetch.active.enid
			ebLayout = s.prefetch.active.layoutKey
			ebStatus = s.prefetch.active.status
			ebErr = s.prefetch.active.errMsg
			if len(s.prefetch.active.chapters) > 0 {
				ebChapters = append([]EbookChapter(nil), s.prefetch.active.chapters...)
			}
		}
		s.prefetch.mu.Unlock()
		if ebEnid != "" {
			st := s.buildEbookPrefetchStatus(ebEnid, ebLayout, ebChapters)
			title := "电子书离线缓存"
			if p, err := s.db.GetProduct(ebEnid); err == nil && strings.TrimSpace(p.Title) != "" {
				title = "缓存电子书：《" + p.Title + "》"
			}
			summary := fmt.Sprintf("已缓存 %d/%d 章 · %d 页", st.CachedChapters, st.TotalChapters, st.CachedPages)
			status := nz(st.Status, ebStatus)
			byID["live:ebook_prefetch:"+ebEnid] = ActivityTask{
				ID:          "live:ebook_prefetch:" + ebEnid,
				Kind:        "ebook_prefetch",
				Title:       title,
				Status:      status,
				Progress:    computePercent(st.CachedChapters, st.TotalChapters),
				Summary:     summary,
				TargetKey:   "ebook:" + ebEnid,
				ProductEnid: ebEnid,
				LessonKind:  "ebook",
				ErrorMsg:    nz(st.Error, ebErr),
				Live:        true,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
		}
	}

	// 4. 实时内存任务：书房批量建库队列（batchPrefetch）
	if s.batchPrefetch != nil {
		snap := s.batchPrefetch.snapshot()
		if snap.Status != "" && snap.Status != "idle" && len(snap.Items) > 0 {
			prog := computePercent(snap.DoneProducts, snap.TotalProducts)
			if snap.TotalLessons > 0 {
				prog = computePercent(snap.CachedLessons, snap.TotalLessons)
			}
			summary := fmt.Sprintf("课程 %d/%d 门 · 已缓存 %d/%d 讲", snap.DoneProducts, snap.TotalProducts, snap.CachedLessons, snap.TotalLessons)
			byID["live:batch_prefetch"] = ActivityTask{
				ID:          "live:batch_prefetch",
				Kind:        "batch_prefetch",
				Title:       "书房批量低速建库",
				Status:      snap.Status,
				Progress:    prog,
				Summary:     summary,
				ProductEnid: snap.CurrentEnid,
				ErrorMsg:    snap.Error,
				Live:        true,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
		}
	}

	// 5. 实时内存任务：语义向量索引 & 电子书全文入脑回填（learnBG）
	if s.learnBG != nil {
		b := s.learnBG
		b.mu.Lock()
		embRunning := b.embRunning
		embLastErr := b.embLastError
		embTotal := b.embTotal
		embModel := b.embModel
		bfRunning := b.backfillRunning
		bfBuilt := b.backfillBuilt
		b.mu.Unlock()

		if embRunning || embLastErr != "" {
			cfg := s.loadEmbeddingConfig()
			model := nz(embModel, cfg.Model)
			indexed, _ := s.db.EmbeddingStats(model)
			status := "running"
			if !embRunning {
				status = "error"
			}
			summary := fmt.Sprintf("模型 %s · 已索引 %d/%d 篇", nz(model, "默认"), indexed, embTotal)
			byID["live:embedding"] = ActivityTask{
				ID:        "live:embedding",
				Kind:      "embedding",
				Title:     "语义向量索引构建",
				Status:    status,
				Progress:  computePercent(indexed, embTotal),
				Summary:   summary,
				ErrorMsg:  embLastErr,
				Live:      true,
				CreatedAt: now,
				UpdatedAt: now,
			}
		}
		if bfRunning {
			byID["live:ebook_backfill"] = ActivityTask{
				ID:        "live:ebook_backfill",
				Kind:      "ebook_backfill",
				Title:     "电子书全文入脑索引",
				Status:    "running",
				Progress:  0,
				Summary:   fmt.Sprintf("已入脑 %d 章", bfBuilt),
				Live:      true,
				CreatedAt: now,
				UpdatedAt: now,
			}
		}
	}

	// 6. 实时内存任务：运行中或异常的 AI 视频任务（videoMgr）
	if s.videoMgr != nil {
		for _, job := range s.videoMgr.ListJobs("") {
			if job.Status == "done" {
				continue
			}
			lk, le, pe := parseTargetKeyRef(job.TargetKey)
			if lk == "" {
				lk = job.TargetKind
			}
			if le == "" {
				le = job.TargetID
			}
			id := "live:video:" + job.ID
			byID[id] = ActivityTask{
				ID:          id,
				Kind:        "video",
				Title:       nz(strings.TrimSpace(job.Title), "AI 讲解视频"),
				Status:      job.Status,
				Progress:    job.Progress,
				Summary:     nz(strings.TrimSpace(job.StageLabel), job.Status),
				TargetKey:   job.TargetKey,
				ProductEnid: pe,
				LessonKind:  lk,
				LessonEnid:  le,
				AssetURL:    nz(job.VideoURL, job.PreviewHTMLURL),
				ErrorMsg:    job.Error,
				Live:        true,
				CreatedAt:   job.CreatedAt,
				UpdatedAt:   job.UpdatedAt,
			}
		}
	}

	// 7. 离线音频下载任务（downloads 表）
	if dls, err := s.db.ListDownloads(); err == nil {
		shown := 0
		for _, dl := range dls {
			active := isActiveTaskStatus(dl.Status)
			if !active && shown >= 30 {
				continue
			}
			shown++
			id := "download:" + dl.Kind + ":" + dl.Enid
			prog := 0
			if dl.Status == "done" {
				prog = 100
			}
			summary := "音频离线下载"
			switch dl.Status {
			case "running":
				summary = "正在下载离线音频"
			case "queued":
				summary = "等待下载离线音频"
			case "done":
				summary = "离线音频已就绪"
			case "error":
				summary = "音频下载失败"
			}
			byID[id] = ActivityTask{
				ID:         id,
				Kind:       "download",
				Title:      nz(strings.TrimSpace(dl.Title), dl.Enid),
				Status:     dl.Status,
				Progress:   prog,
				Summary:    summary,
				TargetKey:  dl.Kind + ":" + dl.Enid,
				LessonKind: dl.Kind,
				LessonEnid: dl.Enid,
				ErrorMsg:   dl.Error,
				Live:       active,
				CreatedAt:  dl.UpdatedAt,
				UpdatedAt:  dl.UpdatedAt,
			}
		}
	}

	out := make([]ActivityTask, 0, len(byID))
	for _, t := range byID {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		aiActive := isActiveTaskStatus(out[i].Status)
		ajActive := isActiveTaskStatus(out[j].Status)
		if aiActive != ajActive {
			return aiActive
		}
		if out[i].UpdatedAt == out[j].UpdatedAt {
			if out[i].CreatedAt == out[j].CreatedAt {
				return out[i].ID > out[j].ID
			}
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	return out
}

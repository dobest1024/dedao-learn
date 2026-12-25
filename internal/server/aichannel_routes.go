package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dedao-learn/internal/dedao"
)

const aiChannelCacheTTL = 6 * time.Hour

func (s *Server) registerAIChannelRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/aichannel/overview", s.handleAIChannelOverview)
	mux.HandleFunc("GET /api/aichannel/topic/{id}", s.handleAIChannelTopic)
}

func (s *Server) aiChannelUID() string {
	var uid string
	_ = s.withAccountReadLock(func() error {
		uid = s.activeUID()
		return nil
	})
	return uid
}

func normalizeAIChannelItem(it *AIChannelItem) {
	if it == nil {
		return
	}
	it.Cover = proxyImgURL(it.Cover)
}

func normalizeAIChannelTopic(t *AIChannelTopic) {
	if t == nil {
		return
	}
	if t.Items == nil {
		t.Items = []AIChannelItem{}
	}
	for i := range t.Items {
		normalizeAIChannelItem(&t.Items[i])
	}
}

func normalizeAIChannelOverview(ov *AIChannelOverview) {
	if ov == nil {
		return
	}
	ov.Info.Logo = proxyImgURL(ov.Info.Logo)
	if ov.Info.SellingPoints == nil {
		ov.Info.SellingPoints = []AIChannelSellingPoint{}
	}
	if ov.Info.Tips == nil {
		ov.Info.Tips = []string{}
	}
	if ov.Vip.Tip == "" {
		for _, tip := range ov.Info.Tips {
			if t := strings.TrimSpace(tip); t != "" {
				ov.Vip.Tip = t
				break
			}
		}
	}
	if ov.Categories == nil {
		ov.Categories = []AIChannelCategory{}
	}
	for i := range ov.Categories {
		if ov.Categories[i].List == nil {
			ov.Categories[i].List = []AIChannelTopic{}
		}
		for j := range ov.Categories[i].List {
			normalizeAIChannelTopic(&ov.Categories[i].List[j])
		}
	}
}

func (s *Server) handleAIChannelOverview(w http.ResponseWriter, r *http.Request) {
	uid := s.aiChannelUID()
	cacheKey := fmt.Sprintf("%d:uid:%s", dedao.DefaultAIChannelID, uid)
	refresh := isRefreshQuery(r)

	var staleCached *AIChannelOverview
	if !refresh {
		if payload, _, updatedAt, ok, err := s.db.GetEntityCache("aichannel_overview", cacheKey); err == nil && ok && payload != "" {
			var cached AIChannelOverview
			if json.Unmarshal([]byte(payload), &cached) == nil {
				normalizeAIChannelOverview(&cached)
				if updatedAt > 0 && s.db.Now().Unix()-updatedAt < int64(aiChannelCacheTTL.Seconds()) {
					writeOK(w, &cached)
					return
				}
				staleCached = &cached
			}
		}
	}

	if s.backend == nil {
		if staleCached != nil {
			writeOK(w, staleCached)
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "得到服务未就绪")
		return
	}

	ov, err := s.backend.AIChannelOverview(dedao.DefaultAIChannelID)
	if err != nil {
		if staleCached != nil {
			writeOK(w, staleCached)
			return
		}
		s.writeBackendErr(w, err)
		return
	}
	if ov == nil {
		ov = &AIChannelOverview{}
	}
	normalizeAIChannelOverview(ov)
	if raw, mErr := json.Marshal(ov); mErr == nil {
		authState := 0
		if uid != "" {
			authState = 1
		}
		_ = s.db.PutEntityCache("aichannel_overview", cacheKey, string(raw), authState)
	}
	writeOK(w, ov)
}

func (s *Server) handleAIChannelTopic(w http.ResponseWriter, r *http.Request) {
	topicID, err := strconv.Atoi(strings.TrimSpace(r.PathValue("id")))
	if err != nil || topicID <= 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "无效的主题 ID")
		return
	}
	uid := s.aiChannelUID()
	cacheKey := fmt.Sprintf("%d:uid:%s", topicID, uid)
	refresh := isRefreshQuery(r)

	var staleCached *AIChannelTopic
	if !refresh {
		if payload, _, updatedAt, ok, gErr := s.db.GetEntityCache("aichannel_topic", cacheKey); gErr == nil && ok && payload != "" {
			var cached AIChannelTopic
			if json.Unmarshal([]byte(payload), &cached) == nil {
				normalizeAIChannelTopic(&cached)
				if updatedAt > 0 && s.db.Now().Unix()-updatedAt < int64(aiChannelCacheTTL.Seconds()) {
					writeOK(w, map[string]any{"topic": &cached})
					return
				}
				staleCached = &cached
			}
		}
	}

	if s.backend == nil {
		if staleCached != nil {
			writeOK(w, map[string]any{"topic": staleCached})
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "得到服务未就绪")
		return
	}

	topic, err := s.backend.AIChannelTopicDetail(topicID)
	if err != nil {
		if staleCached != nil {
			writeOK(w, map[string]any{"topic": staleCached})
			return
		}
		s.writeBackendErr(w, err)
		return
	}
	if topic == nil {
		writeErr(w, http.StatusNotFound, "not_found", "未找到对应的学习圈主题")
		return
	}
	normalizeAIChannelTopic(topic)
	if raw, mErr := json.Marshal(topic); mErr == nil {
		authState := 0
		if uid != "" {
			authState = 1
		}
		_ = s.db.PutEntityCache("aichannel_topic", cacheKey, string(raw), authState)
	}
	writeOK(w, map[string]any{"topic": topic})
}

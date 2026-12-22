package server

import (
	"errors"
	"net/http"
	"path/filepath"

	"dedao-learn/internal/db"
)

// errAccountChanged 表示在异步外部 I/O 期间当前激活账号已发生变化。
var errAccountChanged = errors.New("account changed")

// withAccountReadLock 在账号读锁下确保已购投影与当前激活账号一致后执行 fn（不跨越长外部 I/O 调用）。
func (s *Server) withAccountReadLock(fn func() error) error {
	s.accountMu.RLock()
	if s.libraryUID != s.activeUID() {
		s.accountMu.RUnlock()
		s.accountMu.Lock()
		defer s.accountMu.Unlock()
		uid := s.activeUID()
		if s.libraryUID != uid {
			s.stopAllPrefetches()
			if err := s.db.ActivateLibrary(uid); err != nil {
				return err
			}
			s.libraryUID = uid
		}
		return fn()
	}
	defer s.accountMu.RUnlock()
	return fn()
}

// withAccountWriteCheck 重新获取账号读锁并校验当前账号仍为 expectedUID 后执行 fn。
// 若账号在外部 I/O 期间发生切换，返回 errAccountChanged。
func (s *Server) withAccountWriteCheck(expectedUID string, fn func() error) error {
	s.accountMu.RLock()
	cur := s.activeUID()
	if cur != expectedUID {
		s.accountMu.RUnlock()
		return errAccountChanged
	}
	if s.libraryUID != cur {
		s.accountMu.RUnlock()
		s.accountMu.Lock()
		defer s.accountMu.Unlock()
		cur = s.activeUID()
		if cur != expectedUID {
			return errAccountChanged
		}
		if s.libraryUID != cur {
			s.stopAllPrefetches()
			if err := s.db.ActivateLibrary(cur); err != nil {
				return err
			}
			s.libraryUID = cur
		}
		return fn()
	}
	defer s.accountMu.RUnlock()
	return fn()
}

// handleGetLegacyData GET /api/account/legacy-data
func (s *Server) handleGetLegacyData(w http.ResponseWriter, _ *http.Request) {
	summary, err := s.db.LegacyUnscopedSummary(s.cfg.DataDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "检测历史数据失败")
		return
	}
	writeOK(w, summary)
}

// handleClaimLegacyData POST /api/account/claim-legacy
func (s *Server) handleClaimLegacyData(w http.ResponseWriter, _ *http.Request) {
	scope, err := s.db.LearningScope()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "读取当前账号作用域失败")
		return
	}
	if !db.IsValidClaimScope(scope) {
		writeErr(w, http.StatusBadRequest, "bad_request", "请先登录有效账号后再认领历史数据")
		return
	}
	backupDir := filepath.Join(s.cfg.DataDir, "backups")
	res, err := s.db.ClaimLegacyData(s.cfg.DataDir, backupDir)
	if err != nil {
		s.writeBackendErr(w, err)
		return
	}
	writeOK(w, res)
}

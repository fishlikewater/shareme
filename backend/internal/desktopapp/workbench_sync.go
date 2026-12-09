package desktopapp

import (
	"log"
	"sync"
	"time"

	"shareme/backend/internal/desktopapp/uiviews/store"
)

// workbenchSyncInterval 对齐 v3 SNAPSHOT_REFRESH_INTERVAL_MS=3000。
const workbenchSyncInterval = 3 * time.Second

// workbenchSync 周期性重载 bootstrap 快照，语义对齐 v3 useBootstrapFeed：
// 3 秒静默刷新、单飞、初始失败提示并可恢复、过期快照不覆盖实时进度。
type workbenchSync struct {
	load     func() (DesktopBootstrapSnapshot, error)
	store    *store.Store
	interval time.Duration

	mu      sync.Mutex
	loading bool

	stopOnce sync.Once
	stopCh   chan struct{}
}

func newWorkbenchSync(load func() (DesktopBootstrapSnapshot, error), st *store.Store, interval time.Duration) *workbenchSync {
	return &workbenchSync{load: load, store: st, interval: interval, stopCh: make(chan struct{})}
}

// Start 先立即尝试首次加载，随后按 interval 周期刷新直到 Stop。
func (s *workbenchSync) Start() {
	go func() {
		s.tick(true)
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-s.stopCh:
				return
			case <-ticker.C:
				s.tick(false)
			}
		}
	}()
}

func (s *workbenchSync) Stop() {
	s.stopOnce.Do(func() { close(s.stopCh) })
}

func (s *workbenchSync) tick(initial bool) {
	s.mu.Lock()
	if s.loading {
		s.mu.Unlock()
		return
	}
	s.loading = true
	s.mu.Unlock()

	boot, err := s.load()

	s.mu.Lock()
	s.loading = false
	s.mu.Unlock()

	if err != nil {
		// 与 v3 一致：错误提示只来自初始加载；已就绪后的周期失败保持静默。
		if initial {
			log.Printf("workbench bootstrap: %v", err)
			s.store.SetSyncError("无法连接本机服务")
		}
		return
	}
	s.store.SetSyncError("")
	if !s.store.Ready() {
		s.store.Init(boot.BootstrapSnapshot, boot.EventSeq)
		return
	}
	s.store.Refresh(boot.BootstrapSnapshot, boot.EventSeq)
}

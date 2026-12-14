package desktopapp

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
)

const workbenchStateFile = "workbench-state.json"

// workbenchState 是工作台窗口的本地偏好，与浮球专用的 ui-state.json 分离。
type workbenchState struct {
	SidebarCollapsed bool `json:"sidebarCollapsed"`
	ThemeDark        bool `json:"themeDark"`
}

func loadWorkbenchState(path string) (workbenchState, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return workbenchState{}, false, nil
	}
	if err != nil {
		return workbenchState{}, false, err
	}

	var state workbenchState
	if err := json.Unmarshal(data, &state); err != nil {
		return workbenchState{}, false, err
	}
	return state, true, nil
}

func saveWorkbenchState(path string, state workbenchState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// initialWorkbenchState 读取数据目录下的工作台偏好；读取失败按默认值
// 处理并记录一次。
func initialWorkbenchState(dataDir string) workbenchState {
	state, _, err := loadWorkbenchState(filepath.Join(dataDir, workbenchStateFile))
	if err != nil {
		log.Printf("load workbench state: %v", err)
	}
	return state
}

// workbenchStateSaver 串行化偏好落盘：cur 以启动时读取的 state 为种子，
// 侧栏与主题两个字段各自更新后整体入队，未触碰的字段保持磁盘原值，
// 快速连续切换时最终写入的也一定是最新组合。
type workbenchStateSaver struct {
	mu  sync.Mutex
	cur workbenchState
	ch  chan workbenchState
}

func newWorkbenchStateSaver(path string, initial workbenchState) *workbenchStateSaver {
	s := &workbenchStateSaver{cur: initial, ch: make(chan workbenchState, 1)}
	go s.loop(path)
	return s
}

// Save 是 SaveSidebar 的兼容入口（旧测试与调用保持布尔折叠语义）。
func (s *workbenchStateSaver) Save(collapsed bool) { s.SaveSidebar(collapsed) }

func (s *workbenchStateSaver) SaveSidebar(collapsed bool) {
	s.update(func(state *workbenchState) { state.SidebarCollapsed = collapsed })
}

func (s *workbenchStateSaver) SaveTheme(dark bool) {
	s.update(func(state *workbenchState) { state.ThemeDark = dark })
}

func (s *workbenchStateSaver) update(mutate func(*workbenchState)) {
	s.mu.Lock()
	mutate(&s.cur)
	state := s.cur
	s.mu.Unlock()
	for {
		select {
		case s.ch <- state:
			return
		default:
			select {
			case <-s.ch:
			default:
			}
		}
	}
}

func (s *workbenchStateSaver) loop(path string) {
	for state := range s.ch {
	drain:
		for {
			select {
			case next := <-s.ch:
				state = next
			default:
				break drain
			}
		}
		if err := saveWorkbenchState(path, state); err != nil {
			log.Printf("save workbench state: %v", err)
		}
	}
}

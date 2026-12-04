package hookah

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

var ErrPathIsNotDir = errors.New("path is not a dir")
var validGhEvent = regexp.MustCompile(`^[a-z\d_]{1,30}$`)

// Logger handles Printf
type Logger interface {
	Printf(format string, v ...any)
	Println(v ...any)
}

// HookServer implements net/http.Handler
type HookServer struct {
	RootDir string

	Timeout  time.Duration
	ErrorLog Logger
	InfoLog  Logger

	sync.Mutex
}

// ServerOption sets an option of the HookServer
type ServerOption func(*HookServer) error

// NewHookServer instantiates a new HookServer with some basic validation
// on the root directory
func NewHookServer(rootDir string, options ...ServerOption) (*HookServer, error) {
	absRootDir, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, fmt.Errorf("failed converting server-root '%s' to an absolute path: %w", rootDir, err)
	}

	f, err := os.Open(absRootDir)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}

	if !fi.IsDir() {
		return nil, ErrPathIsNotDir
	}

	server := &HookServer{
		RootDir: absRootDir,
	}

	var errs []error

	for _, option := range options {
		err := option(server)
		errs = append(errs, err)
	}

	return server, errors.Join(errs...)
}

// ServerExecTimeout configures the HookServer per-script execution timeout
func ServerExecTimeout(timeout time.Duration) ServerOption {
	return func(h *HookServer) error {
		h.Timeout = timeout
		return nil
	}
}

// ServerErrorLog configures the HookServer error logger
func ServerErrorLog(log Logger) ServerOption {
	return func(h *HookServer) error {
		h.ErrorLog = log
		return nil
	}
}

// ServerInfoLog configures the HookServer info logger
func ServerInfoLog(log Logger) ServerOption {
	return func(h *HookServer) error {
		h.InfoLog = log
		return nil
	}
}

func (h *HookServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.serveHTTP(w, r, false)
}

// ServeHTTPWithLogPrefixes adds delivery and script context to hook output.
func (h *HookServer) ServeHTTPWithLogPrefixes(w http.ResponseWriter, r *http.Request) {
	h.serveHTTP(w, r, true)
}

func (h *HookServer) serveHTTP(w http.ResponseWriter, r *http.Request, prefixOutput bool) {
	ghEvent := r.Header.Get("X-Github-Event")

	if !validGhEvent.MatchString(ghEvent) {
		http.Error(w, "Request requires valid X-Github-Event", http.StatusBadRequest)
		return
	}

	if ghEvent == "ping" {
		fmt.Fprintln(w, "pong")
		return
	}

	ghDelivery := r.Header.Get("X-GitHub-Delivery")
	if ghDelivery == "" {
		http.Error(w, "Request requires valid X-GitHub-Delivery", http.StatusBadRequest)
		return
	}

	b, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		log.Println(ghDelivery, err)
		return
	}
	buff := bytes.NewReader(b)

	basicHook := &HookJSON{}

	decoder := json.NewDecoder(buff)
	err = decoder.Decode(basicHook)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		log.Println(ghDelivery, err)
		return
	}

	login := basicHook.Repository.Owner.GetLogin()
	repo := basicHook.Repository.Name
	if repo == "" || login == "" {
		msg := "Unexpected JSON HTTP Body"
		http.Error(w, msg, http.StatusBadRequest)
		log.Println(ghDelivery, msg)
		return
	}

	action := basicHook.Action

	fmt.Fprintf(w, "%s/%s", login, repo)

	hook := HookExec{
		RootDir: h.RootDir,
		Data:    buff,
		InfoLog: h.InfoLog,
	}

	var writers hookWriterFactory
	if prefixOutput {
		var outputMu sync.Mutex
		writers = func(path string, stdout, stderr io.Writer) (io.Writer, io.Writer) {
			relPath, err := filepath.Rel(h.RootDir, path)
			if err != nil {
				relPath = path
			}
			makeWriter := func(w io.Writer, stream string) io.Writer {
				return &prefixWriter{w: w, mu: &outputMu, prefix: func() string {
					return fmt.Sprintf("| %s %q %q/%q:%s %q (%s) > ", time.Now().Format("2006/01/02 15:04:05"), ghDelivery, login, repo, ghEvent, relPath, stream)
				}}
			}
			return makeWriter(stdout, "stdout"), makeWriter(stderr, "stderr")
		}
	}

	go func() {
		h.Lock()
		defer h.Unlock()

		err := hook.exec(login, repo, ghEvent, action, h.Timeout, writers,
			"GITHUB_DELIVERY="+ghDelivery,
			"GITHUB_LOGIN="+login,
			"GITHUB_REPO="+repo,
			"GITHUB_EVENT="+ghEvent,
			"GITHUB_ACTION="+action,
			"HOOKAH_SERVER_ROOT="+h.RootDir,
		)
		if err != nil && h.ErrorLog != nil {
			h.ErrorLog.Printf("%s - %s/%s:%s - '%s'", ghDelivery, login, repo, ghEvent, err)
		}
	}()
}

// HookUserJSON exists because some hooks use Login, some use Name
// - it's horribly inconsistent and a bad flaw on GitHubs part
type HookUserJSON struct {
	Login string `json:"login"`
	Name  string `json:"name"`
}

// GetLogin is used to get the login from the data github decided to pass today
func (h *HookUserJSON) GetLogin() string {
	if h.Login != "" {
		return h.Login
	}

	return h.Name
}

// HookJSON represents the minimum body we need to parse
type HookJSON struct {
	Action     string `json:"action,omitempty"`
	Repository struct {
		Name  string       `json:"name"`
		Owner HookUserJSON `json:"owner"`
	} `json:"repository"`
	Sender HookUserJSON `json:"sender"`
}

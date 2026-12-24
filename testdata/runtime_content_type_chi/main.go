package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

func main() {
	mux := chi.NewRouter()
	mux.Get("/runtime-text", runtimeText)
	mux.Get("/runtime-bytes", runtimeBytes)
	mux.Get("/runtime-json", runtimeJson)
	mux.Get("/runtime-local", runtimeLocal)
	mux.Get("/undeclared-bytes", undeclaredBytes)
	mux.Get("/two-const-200", twoConst200)
	mux.Get("/const-runtime-200", constRuntime200)
	mux.Get("/runtime-const-200", runtimeConst200)
	mux.Get("/conditional-runtime-200", conditionalRuntime200)
	mux.Get("/conditional-const-200", conditionalConst200)
	mux.Get("/const-runtime-bytes-200", constRuntimeBytes200)
	mux.Get("/early-return-200", earlyReturn200)
	mux.Get("/two-const-201", twoConst201)
	mux.Get("/const-runtime-201", constRuntime201)
	mux.Get("/runtime-const-201", runtimeConst201)
	mux.Get("/conditional-runtime-201", conditionalRuntime201)
	mux.Get("/conditional-const-201", conditionalConst201)
	mux.Get("/const-runtime-bytes-201", constRuntimeBytes201)
	mux.Get("/early-return-201", earlyReturn201)
	mux.Get("/helper-const-argument", helperConstArgument)
	mux.Get("/helper-runtime-argument", helperRuntimeArgument)
	mux.Get("/helper-argument-after-const", helperArgumentAfterConst)
	mux.Get("/helper-error-branch", helperErrorBranch)
	mux.Get("/runtime-before-error-branch", runtimeBeforeErrorBranch)
	mux.Get("/inline-error-branch", inlineErrorBranch)
	mux.Get("/declared-before-error-branch", declaredBeforeErrorBranch)
	mux.Get("/branch-without-return", branchWithoutReturn)
	_ = http.ListenAndServe(":8080", mux)
}

func runtimeText(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	w.WriteHeader(200)
	_, _ = io.WriteString(w, "x")
}

func runtimeBytes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	_, _ = w.Write([]byte("x"))
}

func runtimeJson(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

func runtimeLocal(w http.ResponseWriter, r *http.Request) {
	contentType := r.URL.Query().Get("type")
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write([]byte("x"))
}

func undeclaredBytes(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte("x"))
}

func twoConst200(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(200)
	_, _ = io.WriteString(w, "x")
}

func constRuntime200(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	w.WriteHeader(200)
	_, _ = io.WriteString(w, "x")
}

func runtimeConst200(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	w.Header().Set("Content-Type", "text/csv")
	w.WriteHeader(200)
	_, _ = io.WriteString(w, "x")
}

func conditionalRuntime200(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	if r.URL.Query().Get("a") != "" {
		w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	}
	w.WriteHeader(200)
	_, _ = io.WriteString(w, "x")
}

func conditionalConst200(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	if r.URL.Query().Get("a") != "" {
		w.Header().Set("Content-Type", "text/csv")
	}
	w.WriteHeader(200)
	_, _ = io.WriteString(w, "x")
}

func constRuntimeBytes200(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	w.WriteHeader(200)
	_, _ = w.Write([]byte("x"))
}

func earlyReturn200(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	file, err := os.Open(r.URL.Query().Get("name"))
	if err != nil {
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(200)
	_, _ = io.Copy(w, file)
}

func twoConst201(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(201)
	_, _ = io.WriteString(w, "x")
}

func constRuntime201(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	w.WriteHeader(201)
	_, _ = io.WriteString(w, "x")
}

func runtimeConst201(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	w.Header().Set("Content-Type", "text/csv")
	w.WriteHeader(201)
	_, _ = io.WriteString(w, "x")
}

func conditionalRuntime201(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	if r.URL.Query().Get("a") != "" {
		w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	}
	w.WriteHeader(201)
	_, _ = io.WriteString(w, "x")
}

func conditionalConst201(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	if r.URL.Query().Get("a") != "" {
		w.Header().Set("Content-Type", "text/csv")
	}
	w.WriteHeader(201)
	_, _ = io.WriteString(w, "x")
}

func constRuntimeBytes201(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	w.WriteHeader(201)
	_, _ = w.Write([]byte("x"))
}

func earlyReturn201(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	file, err := os.Open(r.URL.Query().Get("name"))
	if err != nil {
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(201)
	_, _ = io.Copy(w, file)
}

func helperConstArgument(w http.ResponseWriter, r *http.Request) {
	send(w, r, "image/png", []byte("x"))
}

func helperRuntimeArgument(w http.ResponseWriter, r *http.Request) {
	send(w, r, r.URL.Query().Get("type"), []byte("x"))
}

func helperArgumentAfterConst(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	send(w, r, "image/png", []byte("x"))
}

func send(w http.ResponseWriter, r *http.Request, contentType string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write(body)
}

func helperErrorBranch(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("a") != "" {
		writeError(w, 404)
		return
	}
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	_, _ = w.Write([]byte("x"))
}

func runtimeBeforeErrorBranch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	if r.URL.Query().Get("a") != "" {
		writeError(w, 404)
		return
	}
	_, _ = w.Write([]byte("x"))
}

func inlineErrorBranch(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("a") != "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(404)
		_, _ = w.Write([]byte("x"))
		return
	}
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	_, _ = w.Write([]byte("x"))
}

func declaredBeforeErrorBranch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	if r.URL.Query().Get("a") != "" {
		writeError(w, 404)
		return
	}
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	_, _ = w.Write([]byte("x"))
}

func branchWithoutReturn(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("a") != "" {
		w.Header().Set("Content-Type", "text/csv")
	}
	w.Header().Set("Content-Type", r.URL.Query().Get("type"))
	_, _ = w.Write([]byte("x"))
}

func writeError(w http.ResponseWriter, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "no"})
}

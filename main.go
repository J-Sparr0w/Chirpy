package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync/atomic"
)

type apiConfig struct {
	fileServerHits atomic.Int32
}

func (a *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.fileServerHits.Store(a.fileServerHits.Add(1))
		next.ServeHTTP(w, r)
	})
}

func (a *apiConfig) logMetrics() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Content-Type" ,"text/html")
		w.Write(bytes.NewBufferString(fmt.Sprintf(
`<html>
  <body>
    <h1>Welcome, Chirpy Admin</h1>
    <p>Chirpy has been visited %d times!</p>
  </body>
</html>`, a.fileServerHits.Load())).Bytes())
	})
}

func (a *apiConfig) resetMetrics() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.fileServerHits.Store(0)
		w.WriteHeader(http.StatusOK)
	})
}

func respondWithError(w http.ResponseWriter, code int, resp string) {

	type errorResp struct {
		Error string `json:"error"`
	}

	errResponse := errorResp{
		Error: resp,
	}

	jsonResp, err := json.Marshal(errResponse)

	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.WriteHeader(code)
	w.Write(jsonResp)
}

func (a *apiConfig) validateChirp() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		type chirpType struct {
			Body string `json:"body"`
		}

		type validResp struct {
			Valid bool `json:"valid"`
		}



		chirpBytesJson, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}


		if len(chirpBytesJson) > 140 {
			respondWithError(w, http.StatusBadRequest, "Chirp is too long")
			return
		}

		chirp := chirpType{}
		// log.Printf("Going to unmarshal Chirp: %s", chirpBytesJson)
		err = json.Unmarshal(chirpBytesJson, &chirp)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, err.Error())
			return
		}

		validResponse := validResp{
			Valid: true,
		}

		resp, err := json.Marshal(validResponse)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write(resp)
	})
}

func readinessEndpoint(writer http.ResponseWriter, req *http.Request) {
	writer.Header().Add("Content-Type", "text/plain; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	writer.Write(bytes.NewBufferString("OK").Bytes())
}

func main() {
	port := "8080"

	apiCfg := apiConfig{}

	mux := http.NewServeMux()
	appHandler := http.StripPrefix("/app", http.FileServer(http.Dir(".")))

	mux.Handle("/app/", apiCfg.middlewareMetricsInc(appHandler))

	// automatically returns 405 (METHOD NOT ALLOWED) if, the endpoint is accessed using any other http method other than GET
	mux.Handle("GET /admin/metrics", apiCfg.logMetrics())
	mux.Handle("POST /admin/reset", apiCfg.resetMetrics())
	mux.HandleFunc("GET /api/healthz", readinessEndpoint)
	mux.Handle("POST /api/validate_chirp", apiCfg.validateChirp())

	server := http.Server{
		Addr: ":" + port,
		Handler: mux,
	}
	log.Printf("Serving files at :%s...", port)
	log.Fatal(server.ListenAndServe())
}

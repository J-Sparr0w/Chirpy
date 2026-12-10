package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/J-Sparr0w/Chirpy/internal/database"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

type apiConfig struct {
	platform string
	fileServerHits atomic.Int32
	dbQueries *database.Queries
}

func (a *apiConfig) is_dev() bool {
	if a.platform == "dev" {
		return true
	}
	return false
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
		if !a.is_dev() {
			respondWithError(w, http.StatusForbidden, "")
			return
		}

		if err := a.dbQueries.DeleteUsers(r.Context()); err != nil {
			handleInternalErr(w, err, "")
			return
		}

		a.fileServerHits.Store(0)
		w.WriteHeader(http.StatusOK)

		log.Print("Successfully resetted metrics")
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


func respondWithSuccess(w http.ResponseWriter, cleaned string) {

	type validResp struct {
		Body string `json:"cleaned_body"`
	}

	response := validResp{
		Body: cleaned,
	}

	jsonResp, err := json.Marshal(response)

	if err != nil {
		respondWithError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.WriteHeader(http.StatusOK)
	w.Write(jsonResp)
}

func handleInternalErr(w http.ResponseWriter, err error, display string) bool {
	if err != nil {
		errStr := display
		if errStr == "" {
			errStr = err.Error()
		}

		log.Printf("Error: %s", err.Error())
		respondWithError(w, http.StatusInternalServerError, errStr)
		return true
	}
	return false
}

func filterProfanity(content string) string {
	filterWords := []string{"kerfuffle", "sharbert", "fornax"}
	new := strings.Repeat("*", 4)

	split := strings.Split(content, " ")

	for i, word := range split {
		lower := strings.ToLower(word)
		if slices.Contains(filterWords, lower) {
			split[i] = new
		}
	}

	return strings.Join(split, " ")
}

func (a *apiConfig) validateChirp() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		type chirpType struct {
			Body string `json:"body"`
		}

		chirp := chirpType{}
		err := json.NewDecoder(r.Body).Decode(&chirp)

		if handleInternalErr(w, err, "") {
			return
		}

		if len(chirp.Body) > 140 {
			respondWithError(w, http.StatusBadRequest, "Chirp is too long")
			return
		}

		cleaned := filterProfanity(chirp.Body)

		respondWithSuccess(w, cleaned)
	})
}

func (a *apiConfig) createUsers() http.Handler {
	type createUserJson struct {
		Email string
	}


	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		decodedEmail := createUserJson{}
		if err:=json.NewDecoder(r.Body).Decode(&decodedEmail); err != nil {
			handleInternalErr(w, err, "")
			return
		}
		user, err := a.dbQueries.CreateUser(r.Context(),decodedEmail.Email)
		if err != nil {
			handleInternalErr(w, err, "")
			return
		}

		userForMarshal := toUser(user)
		userJson, err := json.Marshal(userForMarshal)

		if err != nil {
			handleInternalErr(w, err, "")
			return
		}

		w.WriteHeader(http.StatusCreated)
		w.Write(userJson)

		log.Println("Successfully added a new user")
	})
}

func readinessEndpoint(writer http.ResponseWriter, req *http.Request) {
	writer.Header().Add("Content-Type", "text/plain; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	writer.Write(bytes.NewBufferString("OK").Bytes())
}

func main() {
	err := godotenv.Load(".env")
	if err != nil {
		log.Fatal("Environment variable could not be loaded")
	}

	platform := os.Getenv("PLATFORM")

	dbURL := os.Getenv("DB_URL")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		return
	}
	dbQueries := database.New(db)

	port := "8080"

	apiCfg := apiConfig{
		platform: platform,
		dbQueries : dbQueries,
	}

	mux := http.NewServeMux()
	appHandler := http.StripPrefix("/app", http.FileServer(http.Dir(".")))

	mux.Handle("/app/", apiCfg.middlewareMetricsInc(appHandler))

	// automatically returns 405 (METHOD NOT ALLOWED) if, the endpoint is accessed using any other http method other than GET
	mux.Handle("GET /admin/metrics", apiCfg.logMetrics())
	mux.Handle("POST /admin/reset", apiCfg.resetMetrics())
	mux.HandleFunc("GET /api/healthz", readinessEndpoint)
	mux.Handle("POST /api/validate_chirp", apiCfg.validateChirp())
	mux.Handle("POST /api/users", apiCfg.createUsers())

	server := http.Server{
		Addr: ":" + port,
		Handler: mux,
	}
	log.Printf("Serving files at :%s...", port)
	log.Fatal(server.ListenAndServe())
}

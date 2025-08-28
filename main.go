package main

import (
	"crypto/sha1"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"
	"time"

	_ "github.com/lib/pq"
)

var db *sql.DB

// Request payload
type ShortenRequest struct {
	URL string `json:"url"`
}

// Response payload
type ShortenResponse struct {
	ShortURL string `json:"short_url"`
}

func main() {
	// Connect to PostgreSQL
	var err error
	connStr := "postgres://nikhil:mypassword@localhost:5432/urlshortener?sslmode=disable"
	db, err = sql.Open("postgres", connStr)
	if err != nil {
		log.Fatal("Could not connect to PostgreSQL:", err)
	}
	defer db.Close()

	// Create table if not exists
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS urls (
		id SERIAL PRIMARY KEY,
		code TEXT UNIQUE NOT NULL,
		long_url TEXT NOT NULL
	)`)
	if err != nil {
		log.Fatal("Error creating table:", err)
	}

	// Serve frontend
	http.Handle("/", http.FileServer(http.Dir("./static")))

	// Handle /shorten
	http.HandleFunc("/shorten", shortenHandler)

	// Handle redirects
	http.HandleFunc("/r/", redirectHandler)

	log.Println("🚀 Server running at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

// Shorten URL handler
/*func shortenHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(&w, r)

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != "POST" {
		http.Error(w, "Only POST allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ShortenRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil || req.URL == "" {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Generate short code
	shortCode := generateShortCode(req.URL)

	// Insert into DB (ignore duplicates)
	_, err = db.Exec("INSERT INTO urls(long_url, short_code) VALUES($1, $2)", req.URL, shortCode)
	if err != nil {
		log.Println("❌ DB insert error:", err) // <-- add this
		http.Error(w, "DB insert error: "+err.Error(), http.StatusInternalServerError)
		return
	}

	res := ShortenResponse{
		ShortURL: "http://localhost:8080/r/" + shortCode,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
} */

func shortenHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(&w, r)

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != "POST" {
		http.Error(w, "Only POST allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ShortenRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil || req.URL == "" {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	longURL := req.URL

	// 🔹 First, check if URL already exists in DB
	var existingShortCode string
	err = db.QueryRow("SELECT short_code FROM urls WHERE long_url = $1", longURL).Scan(&existingShortCode)
	if err == nil {
		// URL already exists → reuse short code
		json.NewEncoder(w).Encode(ShortenResponse{
			ShortURL: "http://localhost:8080/r/" + existingShortCode,
		})
		return
	}

	// Otherwise, create new short code
	shortCode := generateShortCode(longURL)

	_, err = db.Exec("INSERT INTO urls(long_url, short_code) VALUES($1, $2)", longURL, shortCode)
	if err != nil {
		log.Println("❌ DB insert error:", err)
		http.Error(w, "DB insert error: "+err.Error(), http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(ShortenResponse{
		ShortURL: "http://localhost:8080/r/" + shortCode,
	})
}

// Redirect handler
func redirectHandler(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Path[len("/r/"):]
	if code == "" {
		http.Error(w, "Missing code", http.StatusBadRequest)
		return
	}

	var longURL string
	err := db.QueryRow("SELECT long_url FROM urls WHERE code = $1", code).Scan(&longURL)
	if err == sql.ErrNoRows {
		http.Error(w, "Short URL not found", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, longURL, http.StatusFound)
}

// Generate short code from URL + timestamp
func generateShortCode(longURL string) string {
	h := sha1.New()
	h.Write([]byte(longURL + time.Now().String()))
	hash := h.Sum(nil)

	// take first 6 chars from base64
	shortCode := base64.URLEncoding.EncodeToString(hash)[:6]
	return shortCode
}

// Add CORS headers
func enableCORS(w *http.ResponseWriter, r *http.Request) {
	(*w).Header().Set("Access-Control-Allow-Origin", "*")
	(*w).Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
	(*w).Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

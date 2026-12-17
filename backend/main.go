package main

import (
	"context"
	"crypto/rand"
	"log"
	"net/http"
	"os"
	"os/exec"

	"github.com/joho/godotenv"

	"dhwani/api"
	"dhwani/metadata"
)

func main() {
	appEnv := os.Getenv("APP_ENV")

	switch appEnv {
	case "production":
		err := godotenv.Load(".env")
		if err != nil {
			log.Println("No .env file found; using system environment variables")
		}

	default:
		err := godotenv.Load(".env.local")
		if err != nil {
			log.Println("No .env.local file found; using system environment variables")
		}
	}

	var st metadata.Store
	if url := os.Getenv("DATABASE_URL"); url != "" {
		pg, err := metadata.NewPostgres(context.Background(), url)
		if err != nil {
			log.Fatalf("database: %v", err)
		}
		st = pg
	} else {
		log.Println("DATABASE_URL not set: using in-memory store (data is lost on exit)")
		st = metadata.NewMemory()
	}

	secret := []byte(os.Getenv("JWT_SECRET"))
	if len(secret) < 16 {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			log.Fatal(err)
		}
		log.Println("JWT_SECRET not set (needs 16+ chars): using a random key; sign-ins end when the server restarts")
	}

	for _, name := range []string{"yt-dlp", "deno", "ffmpeg"} {
		path, err := exec.LookPath(name)
		if err != nil {
			log.Printf("[runtime-check] %s NOT FOUND: %v", name, err)
			continue
		}
		log.Printf("[runtime-check] %s found at %s", name, path)
	}

	cmd := exec.Command(
		"yt-dlp",
		"--no-playlist",
		"--no-warnings",
		"--js-runtimes", "deno",
		"--remote-components", "ejs:github",
		"--dump-single-json",
		"--skip-download",
		"https://www.youtube.com/watch?v=TKEgXmaG_Ds",
	)

	out, err := cmd.CombinedOutput()

	log.Printf("[youtube-test] error: %v", err)
	log.Printf("[youtube-test] output: %s", string(out))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("Dhvani API on :%s", port)

	handler := api.CORSMiddleware((&api.Server{Store: st, Secret: secret}).Routes())
	log.Fatal(http.ListenAndServe(":"+port, handler))
}

package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"

	"google.golang.org/api/googleapi"
	"google.golang.org/api/storage/v1"
)

func main() {
	pf, err := os.CreateTemp("/tmp", "memprofile")
	if err != nil {
		log.Fatalf("create temp: %v", err)
	}
	defer func() {
		pprof.Lookup("allocs").WriteTo(pf, 0)
		log.Println("profile:", pf.Name())
	}()

	bucketName := flag.String("b", "karol-test-1234", "bucket name")
	fileToUpload := flag.String("f", "./1.txt", "path to file to upload")
	count := flag.Int("n", 1, "number of times to upload")
	chunkSize := flag.Int("chunk-size", googleapi.DefaultUploadChunkSize, "chunk size (0 disables chunking)")
	useBuffer := flag.Bool("with-buffer", false, "use WithBuffer (fork feature)")

	flag.Parse()

	ctx := context.Background()
	svc, err := storage.NewService(ctx)
	if err != nil {
		log.Fatalf("storage.NewService: %v", err)
	}

	// Pre-allocate a reusable buffer if WithBuffer is enabled
	var buf []byte
	if *useBuffer && *chunkSize > 0 {
		buf = make([]byte, *chunkSize)
		log.Printf("Pre-allocated %d MB buffer for WithBuffer", *chunkSize/1024/1024)
	}

	printMemStats("initial")

	for i := range *count {
		fd, err := os.Open(*fileToUpload)
		if err != nil {
			log.Fatalf("os.Open: %v", err)
		}

		name := fmt.Sprintf("%s-%d.txt", filepath.Clean(fd.Name()), i)

		call := svc.Objects.Insert(*bucketName, &storage.Object{Name: name})
		if *useBuffer && buf != nil {
			call.Media(fd, googleapi.ChunkSize(*chunkSize), googleapi.WithBuffer(buf))
		} else {
			call.Media(fd, googleapi.ChunkSize(*chunkSize))
		}

		obj, err := call.Do()
		if err != nil {
			log.Fatalf("upload: %v", err)
		}

		fd.Close()
		log.Printf("[%d/%d] success: %s", i+1, *count, obj.Name)
		runtime.GC()
		printMemStats(fmt.Sprintf("after upload %d/%d", i+1, *count))
	}

	runtime.GC()
	printMemStats("final (after GC)")
}

func printMemStats(label string) {
	var mStats runtime.MemStats
	runtime.ReadMemStats(&mStats)

	log.Printf("[mem %s] sys=%.2fMB total_alloc=%.2fMB heap_alloc=%.2fMB heap_inuse=%.2fMB heap_objects=%d",
		label,
		toMB(mStats.Sys),
		toMB(mStats.TotalAlloc),
		toMB(mStats.HeapAlloc),
		toMB(mStats.HeapInuse),
		mStats.HeapObjects,
	)
}

func toMB(b uint64) float64 {
	return float64(b) / 1024.0 / 1024.0
}

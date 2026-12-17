package main

import (
    "flag"
    "fmt"
    "log"
    "os"

    "golang.org/x/crypto/bcrypt"
)

func main() {
    pw := flag.String("p", "", "password yang akan di-hash")
    flag.Parse()

    if *pw == "" {
        // Jangan ambil dari argumen: password akan tersimpan di shell history.
        fmt.Fprintln(os.Stderr, "pemakaian: go run ./cmd/hashpw -p 'passwordAnda'")
        os.Exit(1)
    }
    if len(*pw) > 72 {
        log.Fatal("password lebih dari 72 byte; bcrypt akan memotongnya")
    }

    hash, err := bcrypt.GenerateFromPassword([]byte(*pw), bcrypt.DefaultCost)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(string(hash))
}

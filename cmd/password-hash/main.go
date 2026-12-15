package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	fmt.Print("Enter the initial admin password (input is visible): ")
	password, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && len(password) == 0 {
		fmt.Fprintln(os.Stderr, "could not read password")
		os.Exit(1)
	}
	password = strings.TrimRight(password, "\r\n")
	if len(password) < 5 || len(password) > 72 {
		fmt.Fprintln(os.Stderr, "password must be between 5 and 72 bytes")
		os.Exit(1)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not hash password")
		os.Exit(1)
	}
	fmt.Printf("\nBcrypt hash (insert this hash, never the plain password):\n%s\n", hash)
}

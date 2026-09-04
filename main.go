package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"ygo-deck-maker/api"
	"ygo-deck-maker/pdf"
)

const (
	CardsFolder = "./resources/cards"
)

var pdfList []string

func parseLine(line string) (int, string) {
	line = strings.TrimSpace(line)

	parts := strings.SplitN(line, "x", 2)
	if len(parts) != 2 {
		return 1, line
	}

	qtyStr := strings.TrimSpace(parts[0])
	name := strings.TrimSpace(parts[1])

	qty, err := strconv.Atoi(qtyStr)
	if err != nil {
		return 1, name
	}

	return qty, name
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Uso: go run main.go cartas.txt")
		return
	}

	txtFile := os.Args[1]
	os.MkdirAll(CardsFolder, os.ModePerm)

	file, err := os.Open(txtFile)
	if err != nil {
		panic(err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}

		qty, cardName := parseLine(line)
		fmt.Printf("→ %dx %s\n", qty, cardName)

		imgURL, err := api.FetchCardImage(cardName)
		if err != nil {
			fmt.Println("Erro:", err)
			continue
		}

		filename := strings.ReplaceAll(cardName, " ", "_") + ".jpg"
		savePath := filepath.Join(CardsFolder, filename)

		api.DownloadImage(imgURL, savePath)

		for range qty {
			pdfList = append(pdfList, savePath)
		}
	}

	fmt.Println("\nGerando PDF...")
	if err := pdf.GeneratePDF(pdfList); err != nil {
		panic(err)
	}

	fmt.Println("PDF gerado com sucesso!")
}

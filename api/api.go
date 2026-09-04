package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
)

type YgoResponse struct {
	Data []struct {
		Name       string `json:"name"`
		CardImages []struct {
			ImageURL string `json:"image_url"`
		} `json:"card_images"`
	} `json:"data"`
}

func FetchCardImage(cardName string) (string, error) {
	scaped := url.QueryEscape(cardName)
	url := "https://db.ygoprodeck.com/api/v7/cardinfo.php?format=Speed%20Duel&name=" + scaped

	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	var result YgoResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", err
	}

	if len(result.Data) == 0 || len(result.Data[0].CardImages) == 0 {
		return "", fmt.Errorf("imagem não encontrada para '%s'", cardName)
	}

	return result.Data[0].CardImages[0].ImageURL, nil
}

func DownloadImage(url, filepath string) error {
	if _, err := os.Stat(filepath); err == nil {
		return nil
	}

	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	out, err := os.Create(filepath)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	return err
}

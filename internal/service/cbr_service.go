package service

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/beevik/etree"
	"github.com/sirupsen/logrus"
)

// CBRService retrieves the key interest rate from the Central Bank of Russia
// via a SOAP/XML endpoint and adds the bank's margin.
type CBRService struct {
	margin     float64 // bank margin in percentage points
	httpClient *http.Client
	log        *logrus.Logger
}

func NewCBRService(margin float64, log *logrus.Logger) *CBRService {
	return &CBRService{
		margin:     margin,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		log:        log,
	}
}

// GetRate returns the current CBR key rate + bank margin (annual %).
func (s *CBRService) GetRate() (float64, error) {
	soap := s.buildSOAPRequest()
	body, err := s.sendRequest(soap)
	if err != nil {
		return 0, fmt.Errorf("cbr request: %w", err)
	}
	rate, err := s.parseXMLResponse(body)
	if err != nil {
		return 0, fmt.Errorf("cbr parse: %w", err)
	}
	total := rate + s.margin
	s.log.WithFields(logrus.Fields{"cbr_rate": rate, "margin": s.margin, "total": total}).Info("CBR rate fetched")
	return total, nil
}

func (s *CBRService) buildSOAPRequest() string {
	fromDate := time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	toDate := time.Now().Format("2006-01-02")
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<soap12:Envelope xmlns:soap12="http://www.w3.org/2003/05/soap-envelope">
    <soap12:Body>
        <KeyRate xmlns="http://web.cbr.ru/">
            <fromDate>%s</fromDate>
            <ToDate>%s</ToDate>
        </KeyRate>
    </soap12:Body>
</soap12:Envelope>`, fromDate, toDate)
}

func (s *CBRService) sendRequest(soapBody string) ([]byte, error) {
	req, err := http.NewRequest("POST",
		"https://www.cbr.ru/DailyInfoWebServ/DailyInfo.asmx",
		bytes.NewBufferString(soapBody))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
	req.Header.Set("SOAPAction", "http://web.cbr.ru/KeyRate")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http do: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	return raw, nil
}

func (s *CBRService) parseXMLResponse(raw []byte) (float64, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(raw); err != nil {
		return 0, fmt.Errorf("parse xml: %w", err)
	}
	elements := doc.FindElements("//diffgram/KeyRate/KR")
	if len(elements) == 0 {
		return 0, errors.New("no KeyRate data in CBR response")
	}
	rateEl := elements[0].FindElement("./Rate")
	if rateEl == nil {
		return 0, errors.New("Rate element missing in CBR response")
	}
	var rate float64
	if _, err := fmt.Sscanf(rateEl.Text(), "%f", &rate); err != nil {
		return 0, fmt.Errorf("parse rate value: %w", err)
	}
	return rate, nil
}

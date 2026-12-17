package driver

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/base64"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	pb "github.com/apache/rocketmq-clients/golang/v5/protocol/v2"
)

const maxBody = 256 << 10

func messageEvent(msg *pb.Message) Event {
	props := msg.GetSystemProperties()
	e := Event{Kind: "message", At: time.Now().UnixMilli(), Topic: msg.GetTopic().GetName(), ID: props.GetMessageId(),
		Tag: props.GetTag(), Keys: strings.Join(props.GetKeys(), ", "), Attempt: props.GetDeliveryAttempt()}
	if born := props.GetBornTimestamp(); born != nil {
		e.Born = born.AsTime().UnixMilli()
	}
	body := msg.GetBody()
	if props.GetBodyEncoding() == pb.Encoding_GZIP {
		body = decompress(body)
	}
	if len(body) > maxBody {
		e.Truncated = true
		cut := maxBody
		for cut > maxBody-utf8.UTFMax && !utf8.RuneStart(body[cut]) {
			cut--
		}
		if utf8.Valid(body[:cut]) {
			body = body[:cut]
		}
	}
	if utf8.Valid(body) {
		e.Body = string(body)
	} else {
		const prefix = "base64:"
		const limit = (maxBody - len(prefix)) / 4 * 3
		if len(body) > limit {
			body = body[:limit]
			e.Truncated = true
		}
		e.Body = prefix + base64.StdEncoding.EncodeToString(body)
	}
	return e
}

// RocketMQ producers can use either gzip or zlib for the GZIP wire encoding.
// Limit decompressed output before allocating a display string.
func decompress(body []byte) []byte {
	var r io.ReadCloser
	var err error
	if bytes.HasPrefix(body, []byte{0x1f, 0x8b}) {
		r, err = gzip.NewReader(bytes.NewReader(body))
	} else {
		r, err = zlib.NewReader(bytes.NewReader(body))
	}
	if err != nil {
		return body
	}
	defer r.Close()
	out, err := io.ReadAll(io.LimitReader(r, maxBody+1))
	if err != nil {
		return body
	}
	return out
}

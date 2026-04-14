/*
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package ecs

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"

	"github.com/pkg/errors"
)

// ecsUserDataMaxBytes is the Alibaba Cloud ECS limit for UserData **before** Base64 encoding.
// See https://www.alibabacloud.com/help/doc-detail/49121.htm
const ecsUserDataMaxBytes = 32768

func gzipBytes(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		return nil, errors.Wrap(err, "gzip write")
	}
	if err := w.Close(); err != nil {
		return nil, errors.Wrap(err, "gzip close")
	}
	return buf.Bytes(), nil
}

// encodeUserDataForECS returns Base64-encoded payload for RunInstances.UserData.
// Cloud-init on Linux accepts gzip-compressed user-data (magic 0x1f8b) and decompresses it automatically.
//
// UncompressedUserData (aligned with CAPA/AWSMachine):
//   - nil: gzip only when raw length exceeds ecsUserDataMaxBytes (required for Aliyun limit).
//   - true: never gzip; error if raw exceeds limit.
//   - false: always gzip (smaller on wire; required when bootstrap secret is large).
func encodeUserDataForECS(raw []byte, uncompressed *bool) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}

	payload := raw
	switch {
	case uncompressed != nil && *uncompressed:
		if len(payload) > ecsUserDataMaxBytes {
			return "", errors.Errorf(
				"user data is %d bytes; Alibaba Cloud ECS allows at most %d bytes before Base64 encoding — set spec.uncompressedUserData to false on AliCloudMachine( Template) to gzip, or reduce bootstrap payload",
				len(payload), ecsUserDataMaxBytes)
		}
	case uncompressed != nil && !*uncompressed:
		gz, err := gzipBytes(raw)
		if err != nil {
			return "", err
		}
		if len(gz) > ecsUserDataMaxBytes {
			return "", errors.Errorf("user data is %d bytes after gzip; still exceeds ECS limit of %d bytes before Base64 encoding", len(gz), ecsUserDataMaxBytes)
		}
		payload = gz
	default:
		if len(payload) > ecsUserDataMaxBytes {
			gz, err := gzipBytes(raw)
			if err != nil {
				return "", err
			}
			if len(gz) > ecsUserDataMaxBytes {
				return "", errors.Errorf("user data is %d bytes raw and %d bytes after gzip; both exceed ECS limit of %d bytes before Base64 encoding", len(raw), len(gz), ecsUserDataMaxBytes)
			}
			payload = gz
		}
	}

	return base64.StdEncoding.EncodeToString(payload), nil
}

// Copyright The go-storage Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package onedrive

// the refactor of github.com/goh-chunlin/go-onedrive/onedrive upper layer functions since its internal implementation does not meet our needs.
// 1. refactor all URL to support path(instead of item id).
// 2. basic onedrive item struct, add we needed information like etag and so on.
// 3. refactor list to support pagination.
// 4. refactor write/read function with io.reader.
// 5. add new upload functions with `upload session`.
import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/goh-chunlin/go-onedrive/onedrive"
)

const MB = 1024 * 1024
const OneTimeUploadedSizeLimit = int64(60 * MB)

type onedriveClient struct {
	client *onedrive.Client
}

// Item is the basic definition of onedrive item.
type Item struct {
	ID                   string                    `json:"id"`
	Name                 string                    `json:"name"`
	Etag                 string                    `json:"eTag"`
	LastModifiedDateTime time.Time                 `json:"lastModifiedDateTime"`
	DownloadURL          string                    `json:"@microsoft.graph.downloadUrl"`
	Size                 int64                     `json:"size"`
	CreatedBy            CreatedBy                 `json:"createdBy"`
	File                 *onedrive.DriveItemFile   `json:"file"`
	Folder               *onedrive.DriveItemFolder `json:"folder"`
}

type CreatedBy struct {
	User onedrive.User `json:"user"`
}

type ItemList struct {
	ODataContext string  `json:"@odata.context"`
	Count        int     `json:"@odata.count"`
	NextLink     string  `json:"@odata.nextLink"`
	Items        []*Item `json:"value"`
}

// GetItem gets item from onedrive.
func (o *onedriveClient) GetItem(ctx context.Context, absPath string) (*Item, error) {
	if !path.IsAbs(absPath) {
		return nil, errors.New(fmt.Sprintf("%s not an absolute path", absPath))
	}

	var apiURL string

	if isRoot(absPath) {
		apiURL = "me/drive/root"
	} else {
		apiURL = "me/drive/root:" + url.PathEscape(absPath)
	}

	req, err := o.client.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, err
	}

	var driveItem *Item
	err = o.client.Do(ctx, req, false, &driveItem)
	if err != nil {
		return nil, err
	}

	if driveItem == nil {
		return nil, errors.New("missing OneDrive item")
	}
	return driveItem, nil
}

// The download URL is already authorized. Keep the Graph token off this request.
func (o *onedriveClient) DownloadItem(ctx context.Context, absPath, byteRange string) (*http.Response, error) {
	i, err := o.GetItem(ctx, absPath)
	if err != nil {
		return nil, err
	}
	if i.DownloadURL == "" {
		return nil, errors.New("missing OneDrive download URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, i.DownloadURL, nil)
	if err != nil {
		return nil, err
	}
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	return (&http.Client{}).Do(req)
}

// DeleteItem delete an item from one drive.
func (o *onedriveClient) DeleteItem(ctx context.Context, absPath string) error {
	if !path.IsAbs(absPath) {
		return errors.New("not an absoulute path")
	}

	var apiURL string

	if isRoot(absPath) {
		apiURL = "me/drive/root"
	} else {
		apiURL = "me/drive/root:" + url.PathEscape(absPath)
	}

	req, err := o.client.NewRequest("DELETE", apiURL, nil)
	if err != nil {
		return err
	}

	err = o.client.Do(ctx, req, false, nil)
	if err != nil {
		return err
	}

	return err
}

type CreateUploadSessionRequest struct {
	ConflictBehavior string `json:"@microsoft.graph.conflictBehavior"`
	FileSize         int64  `json:"fileSize"`
	Description      string `json:"description"`
}

type CreateUploadSessionResponse struct {
	UploadURL string `json:"uploadUrl"`
}

// createUploadSession create an upload session
// ref: https://docs.microsoft.com/en-us/graph/api/driveitem-createuploadsession#create-an-upload-session
func (o *onedriveClient) createUploadSession(ctx context.Context, absPath string, size int64, description string) (uploadUrl string, err error) {
	reqBody := CreateUploadSessionRequest{
		ConflictBehavior: "replace",
		FileSize:         size,
		Description:      description,
	}

	apiURL := "me/drive/root:" + url.PathEscape(absPath) + ":/createUploadSession"

	req, err := o.client.NewRequest("POST", apiURL, reqBody)
	if err != nil {
		return
	}

	var response *CreateUploadSessionResponse
	err = o.client.Do(ctx, req, false, &response)
	if err != nil {
		return
	}

	if response == nil || response.UploadURL == "" {
		return "", errors.New("missing OneDrive upload URL")
	}
	uploadUrl = response.UploadURL

	return
}

// cancelUploadSession cancel an upload session.
// ref: https://docs.microsoft.com/en-us/graph/api/driveitem-createuploadsession#cancel-the-upload-session
func (o *onedriveClient) cancelUploadSession(ctx context.Context, uploadUrl string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, uploadUrl, nil)
	if err != nil {
		return err
	}

	return o.client.Do(ctx, req, true, nil)
}

// An upload session with zero fragments would never commit a file.
func (o *onedriveClient) uploadEmpty(ctx context.Context, absPath, contentType string) error {
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	req, err := o.client.NewFileUploadRequest("me/drive/root:"+url.PathEscape(absPath)+":/content", contentType, bytes.NewReader(nil))
	if err != nil {
		return err
	}
	var item Item
	return o.client.Do(ctx, req, false, &item)
}

// Upload uploads file in multipart(each within 60MB).
// ref: https://docs.microsoft.com/en-us/graph/api/driveitem-createuploadsession#upload-bytes-to-the-upload-session
func (o *onedriveClient) Upload(ctx context.Context, absPath string, fileSize int64, r io.Reader, description, contentType string) (n int64, err error) {
	if !path.IsAbs(absPath) {
		return 0, errors.New("please provide the abspath")
	}

	// get onedrive upload url
	uploadUrl, err := o.createUploadSession(ctx, absPath, fileSize, description)
	if err != nil {
		return
	}

	defer func() {
		if err != nil {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_ = o.cancelUploadSession(cleanup, uploadUrl)
		}
	}()

	// init upload size
	// max 60MB one time
	oneTimeUploadedSize := OneTimeUploadedSizeLimit
	if fileSize < oneTimeUploadedSize {
		oneTimeUploadedSize = fileSize
	}

	for n < fileSize {
		// upload segment
		// make minimum needed length, avoid memory waste
		segment := make([]byte, minInt64(oneTimeUploadedSize, fileSize-n))
		if err := ctx.Err(); err != nil {
			return n, err
		}
		nowSize, err := io.ReadFull(r, segment)
		if err != nil {
			return n, err
		}
		bn := bytes.NewReader(segment)

		req, err := http.NewRequestWithContext(ctx, "PUT", uploadUrl, bn)
		if err != nil {
			return n, err
		}

		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		req.Header.Add("Content-Length", strconv.Itoa(nowSize))
		req.Header.Add("Content-Range", fmt.Sprintf("bytes %d-%d/%d", n, n+int64(nowSize)-1, fileSize))

		// needn't authentication, so use plain http client
		// ref: https://docs.microsoft.com/en-us/graph/api/driveitem-createuploadsession#remarks
		client := &http.Client{}
		res, err := client.Do(req)
		if err != nil {
			return n, err
		}
		closeErr := res.Body.Close()
		if res.StatusCode != 202 && res.StatusCode != 201 && res.StatusCode != 200 {
			return n, fmt.Errorf("upload failed with HTTP status %d", res.StatusCode)
		}
		if closeErr != nil {
			return n, closeErr
		}

		n += int64(nowSize)
	}

	return
}

// List list items based of the absPath, with skipToken opts.
// ref: https://docs.microsoft.com/en-us/graph/api/driveitem-list-children
//
//	https://docs.microsoft.com/en-us/graph/query-parameters
func (o *onedriveClient) List(ctx context.Context, absPath string, skipToken string, limit uint32) (items []*Item, nextSkipToken string, err error) {
	if !path.IsAbs(absPath) {
		err = errors.New("please provide the abspath")
		return
	}

	apiURL := "me/drive/root/children"
	if !isRoot(absPath) {
		apiURL = fmt.Sprintf("me/drive/root:%s:/children", url.PathEscape(absPath))
	}
	apiURL += fmt.Sprintf("?$top=%d", limit)
	if skipToken != "" {
		apiURL += "&$skiptoken=" + url.QueryEscape(skipToken)
	}

	req, err := o.client.NewRequest("GET", apiURL, nil)
	if err != nil {
		return
	}

	var response ItemList
	err = o.client.Do(ctx, req, false, &response)
	if err != nil {
		return
	}

	if response.NextLink != "" {
		next, parseErr := url.Parse(response.NextLink)
		if parseErr != nil {
			return nil, "", errors.New("invalid OneDrive next link")
		}
		nextSkipToken = next.Query().Get("$skiptoken")
		if nextSkipToken == "" {
			return nil, "", errors.New("missing OneDrive continuation token")
		}
		if nextSkipToken == skipToken {
			return nil, "", io.ErrNoProgress
		}
	}

	items = response.Items

	return
}

func isRoot(path string) bool {
	if filepath.Join("/", path) == "/" {
		return true
	}

	return false
}

// isFile judge file type(file)
func isFile(item *Item) bool {
	if item.File != nil {
		return true
	}

	return false
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}

	return b
}

// isNotFoundError check onedrive error whether is itemNotFound
func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}

	return strings.Contains(err.Error(), "itemNotFound")
}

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
package us3_test

import (
	"fmt"

	"github.com/rgglez/go-storage/services/us3"
	"github.com/rgglez/go-storage/v5/pairs"
)

func ExampleNewStorager() {
	st, err := us3.NewStorager(
		pairs.WithCredential("hmac:PUBLIC_KEY:PRIVATE_KEY"),
		pairs.WithEndpoint("https://s3-cn-bj.ufileos.com"),
		pairs.WithName("my-bucket"),
		pairs.WithWorkDir("/data/"),
	)
	if err != nil {
		panic(err)
	}
	fmt.Println(st.Metadata().Name, st.Metadata().WorkDir)
	// Output: my-bucket /data/
}

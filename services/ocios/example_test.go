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
package ocios_test

import (
	"fmt"
	"github.com/rgglez/go-storage/services/ocios"
	"github.com/rgglez/go-storage/v5/pairs"
)

func ExampleNewStorager() {
	st, err := ocios.NewStorager(
		pairs.WithCredential("file:/home/user/.oci/config"),
		pairs.WithLocation("us-ashburn-1"),
		pairs.WithName("my-bucket"),
		pairs.WithWorkDir("/data/"),
	)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(st.Metadata().Name)
}

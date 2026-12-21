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
package cephfs

import (
	"fmt"
	"os"

	"github.com/rgglez/go-storage/v5/services"
	"golang.org/x/sys/unix"
)

// Check the opened directory, so a missing mount cannot redirect writes to a local disk.
func checkMount(root *os.Root) error {
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	var stat unix.Statfs_t
	if err := unix.Fstatfs(int(dir.Fd()), &stat); err != nil {
		return err
	}
	if uint32(stat.Type) != unix.CEPH_SUPER_MAGIC {
		return fmt.Errorf("%w: work_dir must be on a kernel CephFS mount", services.ErrRestrictionDissatisfied)
	}
	return nil
}

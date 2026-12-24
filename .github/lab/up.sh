#!/usr/bin/env bash
# Starts the test server of a module, prepares its bucket and prints the
# variables that enable the integration tests. Prints nothing if the module
# has no server here.
#
#   set -a; source <(.github/lab/up.sh services/s3); set +a
#
# Stop the servers with: docker compose -p gostorage-test -f .github/lab/compose.yaml down
set -euo pipefail

module=${1:?usage: up.sh <module directory>}
service=${module#services/}
host=${LAB_HOST:-127.0.0.1}
bucket=gostorage-test

lab() { docker compose -p "${LAB_PROJECT:-gostorage-test}" -f "$(dirname "${BASH_SOURCE[0]}")/compose.yaml" "$@" </dev/null >&2; }
retry() {
	for _ in $(seq 60); do
		"$@" >/dev/null 2>&1 && return
		sleep 1
	done
	echo "up.sh: not ready: $*" >&2
	return 1
}
http() { retry curl --noproxy '*' -fsS --max-time 5 "$@"; }

case $service in
s3 | minio | obs | us3)
	lab up -d minio
	http "http://$host:9000/minio/health/ready"
	aws() { lab run --rm aws --endpoint-url http://minio:9000 "$@"; }
	aws s3api head-bucket --bucket $bucket || aws s3 mb "s3://$bucket"
	name=${service^^}
	echo "STORAGE_${name}_NAME=$bucket"
	echo "STORAGE_${name}_CREDENTIAL=hmac:gostoragelab:local-minio-pruebas"
	if [ "$service" = us3 ]; then
		echo "STORAGE_US3_ENDPOINT=http://$host:9000"
	else
		echo "STORAGE_${name}_ENDPOINT=http:$host:9000"
	fi
	echo "STORAGE_${name}_LOCATION=us-east-1"
	echo "AWS_EC2_METADATA_DISABLED=true"
	;;
azblob)
	# Public development account of Azurite.
	key='Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw=='
	lab up -d azurite
	retry lab run --rm azcli storage container create --name $bucket \
		--connection-string "DefaultEndpointsProtocol=http;AccountName=devstoreaccount1;AccountKey=$key;BlobEndpoint=http://127.0.0.1:10000/devstoreaccount1;"
	echo "STORAGE_AZBLOB_NAME=$bucket"
	echo "STORAGE_AZBLOB_ENDPOINT=http:devstoreaccount1.blob.localhost:10000"
	echo "STORAGE_AZBLOB_CREDENTIAL=hmac:devstoreaccount1:$key"
	;;
gcs)
	lab up -d gcs
	http "http://$host:4443/storage/v1/b"
	curl --noproxy '*' -fsS "http://$host:4443/storage/v1/b/$bucket" >/dev/null 2>&1 ||
		curl --noproxy '*' -fsS -H 'Content-Type: application/json' -d "{\"name\":\"$bucket\"}" \
			"http://$host:4443/storage/v1/b?project=gostorage-lab" >&2
	echo "STORAGE_EMULATOR_HOST=http://$host:4443"
	echo "STORAGE_GCS_NAME=$bucket"
	echo "STORAGE_GCS_PROJECT_ID=gostorage-lab"
	;;
ftp)
	lab up -d ftp
	http "ftp://user:password@$host:2121/"
	echo "STORAGE_FTP_ENDPOINT=tcp:$host:2121"
	echo "STORAGE_FTP_CREDENTIAL=basic:user:password"
	;;
ipfs)
	lab up -d ipfs
	http -X POST "http://$host:5001/api/v0/id"
	echo "STORAGE_IPFS_ENDPOINT=http:$host:5001"
	echo "STORAGE_IPFS_GATEWAY=http:$host:8081"
	;;
webdav)
	lab up -d webdav
	http -u lab:local-dav "http://$host:8082/"
	echo "STORAGE_WEBDAV_ENDPOINT=http://$host:8082"
	echo "STORAGE_WEBDAV_CREDENTIAL=basic:lab:local-dav"
	;;
hdfs)
	lab up -d hdfs
	# Succeeds once the DataNode accepts blocks and the NameNode leaves safe mode.
	retry lab exec -T hdfs bash -c 'echo ready | hdfs dfs -fs hdfs://hdfs:8020 -put -f - /ready'
	echo "STORAGE_HDFS_ENDPOINT=tcp:$host:8020"
	;;
fs) ;;
.)
	echo "STORAGE_AUDIT_TEST=on"
	exit
	;;
*) exit ;;
esac
echo "STORAGE_${service^^}_INTEGRATION_TEST=on"

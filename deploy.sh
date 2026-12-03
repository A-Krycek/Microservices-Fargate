#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
export AWS_PAGER='' AWS_DEFAULT_REGION=us-east-1
export DOCKER_BUILDKIT=0
A=$(aws sts get-caller-identity --query Account --output text)
R=$A.dkr.ecr.us-east-1.amazonaws.com
C=microservices-fargate
: "${ACCESS_CIDR:?Define ACCESS_CIDR con tu IP publica /32}"
V=$(aws ec2 describe-vpcs --filters Name=isDefault,Values=true --query 'Vpcs[0].VpcId' --output text)
[[ $V != None ]] || { echo 'Se requiere VPC predeterminada'; exit 1; }
S=$(aws ec2 describe-subnets --filters Name=vpc-id,Values="$V" --query 'Subnets[0].SubnetId' --output text)
SG=$(aws ec2 describe-security-groups --filters Name=vpc-id,Values="$V" Name=group-name,Values="$C" --query 'SecurityGroups[0].GroupId' --output text)
if [[ $SG == None ]]; then SG=$(aws ec2 create-security-group --group-name "$C" --description 'Microservices lab' --vpc-id "$V" --query GroupId --output text); fi
aws ec2 authorize-security-group-ingress --group-id "$SG" --protocol tcp --port 8000-8003 --cidr "$ACCESS_CIDR" || echo 'Revisar regla si no existe'
TRUST='{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"ecs-tasks.amazonaws.com"},"Action":"sts:AssumeRole"}]}'
role(){ aws iam get-role --role-name "$1" >/dev/null 2>&1 || aws iam create-role --role-name "$1" --assume-role-policy-document "$TRUST" >/dev/null; }
role "$C-exec"
aws iam attach-role-policy --role-name "$C-exec" --policy-arn arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy
aws ecs create-cluster --cluster-name "$C" >/dev/null
aws ecr get-login-password | docker login --username AWS --password-stdin "$R"
for spec in users:usuarios:8000 auth:auth:8001 orders:pedidos:8002 products:productos:8003; do
 IFS=: read -r n dir port <<< "$spec"
 repo="$C-$n"; image="$R/$repo:latest"; task="$C-$n"
 aws dynamodb describe-table --table-name "${n}_table" >/dev/null
 aws ecr describe-repositories --repository-names "$repo" >/dev/null 2>&1 || aws ecr create-repository --repository-name "$repo" >/dev/null
 docker build --force-rm -t "$image" "servicio-$dir"
 docker push "$image"
 docker image rm "$image"
 docker image prune -f
 role "$task"
 aws iam put-role-policy --role-name "$task" --policy-name table-access --policy-document "{\"Version\":\"2012-10-17\",\"Statement\":[{\"Effect\":\"Allow\",\"Action\":[\"dynamodb:GetItem\",\"dynamodb:PutItem\",\"dynamodb:Scan\",\"dynamodb:UpdateItem\",\"dynamodb:DeleteItem\"],\"Resource\":\"arn:aws:dynamodb:us-east-1:$A:table/${n}_table\"}]}"
 aws logs describe-log-groups --log-group-name-prefix "/ecs/$task" --query 'logGroups[].logGroupName' --output text | grep -Fx "/ecs/$task" >/dev/null || aws logs create-log-group --log-group-name "/ecs/$task"
 aws logs put-retention-policy --log-group-name "/ecs/$task" --retention-in-days 7
 sleep 15
 cat > /tmp/fargate-task.json <<EOF
{"family":"$task","networkMode":"awsvpc","requiresCompatibilities":["FARGATE"],"cpu":"256","memory":"512","executionRoleArn":"arn:aws:iam::$A:role/$C-exec","taskRoleArn":"arn:aws:iam::$A:role/$task","containerDefinitions":[{"name":"$n","image":"$image","essential":true,"portMappings":[{"containerPort":$port}],"environment":[{"name":"DB_TYPE","value":"dynamodb"},{"name":"AWS_REGION","value":"us-east-1"},{"name":"DYNAMODB_TABLE","value":"${n}_table"}],"logConfiguration":{"logDriver":"awslogs","options":{"awslogs-group":"/ecs/$task","awslogs-region":"us-east-1","awslogs-stream-prefix":"ecs"}}}]}
EOF
 td=$(aws ecs register-task-definition --cli-input-json file:///tmp/fargate-task.json --query taskDefinition.taskDefinitionArn --output text)
 state=$(aws ecs describe-services --cluster "$C" --services "$task" --query 'services[0].status' --output text)
 if [[ $state == ACTIVE ]]; then aws ecs update-service --cluster "$C" --service "$task" --task-definition "$td" --force-new-deployment >/dev/null; else aws ecs create-service --cluster "$C" --service-name "$task" --task-definition "$td" --desired-count 1 --launch-type FARGATE --network-configuration "awsvpcConfiguration={subnets=[$S],securityGroups=[$SG],assignPublicIp=ENABLED}" >/dev/null; fi
 done
aws ecs wait services-stable --cluster "$C" --services "$C-users" "$C-auth" "$C-orders" "$C-products"
bash endpoints.sh

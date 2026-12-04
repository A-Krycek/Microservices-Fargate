#!/usr/bin/env bash
set -euo pipefail
export AWS_DEFAULT_REGION=us-east-1 AWS_PAGER=''
C=microservices-fargate
for n in users auth orders products; do
 aws ecs delete-service --cluster "$C" --service "$C-$n" --force || true
 done
aws ecs wait services-inactive --cluster "$C" --services "$C-users" "$C-auth" "$C-orders" "$C-products"
for n in users auth orders products; do
 for td in $(aws ecs list-task-definitions --family-prefix "$C-$n" --query 'taskDefinitionArns[]' --output text); do aws ecs deregister-task-definition --task-definition "$td" >/dev/null; done
 aws ecr delete-repository --repository-name "$n-api" --force || true
 aws logs delete-log-group --log-group-name "/ecs/$C-$n" || true
 aws iam delete-role-policy --role-name "$C-$n" --policy-name table-access || true
 aws iam delete-role --role-name "$C-$n" || true
 if [[ ${DELETE_TABLES:-no} == yes ]]; then aws dynamodb delete-table --table-name "${n}_table"; fi
 done
aws ecs delete-cluster --cluster "$C"
aws iam detach-role-policy --role-name "$C-exec" --policy-arn arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy
aws iam delete-role --role-name "$C-exec"
for sg in $(aws ec2 describe-security-groups --filters Name=group-name,Values="$C" --query 'SecurityGroups[].GroupId' --output text); do aws ec2 delete-security-group --group-id "$sg"; done

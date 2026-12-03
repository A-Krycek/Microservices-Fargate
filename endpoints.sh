#!/usr/bin/env bash
set -euo pipefail
export AWS_DEFAULT_REGION=us-east-1 AWS_PAGER=''
C=microservices-fargate
for spec in users:8000 auth:8001 orders:8002 products:8003; do
 IFS=: read -r n port <<< "$spec"
 t=$(aws ecs list-tasks --cluster "$C" --service-name "$C-$n" --desired-status RUNNING --query 'taskArns[0]' --output text)
 eni=$(aws ecs describe-tasks --cluster "$C" --tasks "$t" --query 'tasks[0].attachments[0].details[?name==`networkInterfaceId`].value | [0]' --output text)
 ip=$(aws ec2 describe-network-interfaces --network-interface-ids "$eni" --query 'NetworkInterfaces[0].Association.PublicIp' --output text)
 echo "$n http://$ip:$port"
done

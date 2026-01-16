#!/bin/bash

# Test script for ddlog CLI
# Usage: ./test_ddlog.sh

echo "==================================================================="
echo "ddlog CLI Test Script"
echo "==================================================================="
echo ""

# Check if environment variables are set
if [ -z "$DD_API_KEY" ]; then
    echo "❌ DD_API_KEY is not set"
    echo "   Please run: export DD_API_KEY=\"your-key\""
    exit 1
else
    echo "✅ DD_API_KEY is set"
fi

if [ -z "$DD_APP_KEY" ]; then
    echo "❌ DD_APP_KEY is not set"
    echo "   Please run: export DD_APP_KEY=\"your-key\""
    exit 1
else
    echo "✅ DD_APP_KEY is set"
fi

echo ""
echo "==================================================================="
echo "Test 1: Basic Search (last 1 hour, limit 5)"
echo "==================================================================="
./bin/ddlog search --query "status:error" --from 1h --limit 5 -v

echo ""
echo "==================================================================="
echo "Test 2: Search with JSON output"
echo "==================================================================="
./bin/ddlog search --query "status:error" --from 30m --limit 3 --output json

echo ""
echo "==================================================================="
echo "Test 3: Service-specific search"
echo "==================================================================="
./bin/ddlog search --service "api" --from 2h --limit 5

echo ""
echo "==================================================================="
echo "Test 4: Check cache stats"
echo "==================================================================="
./bin/ddlog cache stats

echo ""
echo "==================================================================="
echo "All tests completed!"
echo "==================================================================="

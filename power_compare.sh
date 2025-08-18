#!/bin/bash

SERVICE_NAME=system-monitor.service

# directory to store results
RESULTS_DIR=./power_runs
mkdir -p $RESULTS_DIR

# find PID of the service
PID=$(systemctl --user show -p MainPID --value $SERVICE_NAME)
if [[ -z $PID ]]; then
  echo "Service $SERVICE_NAME is not running or no PID found."
  exit 1
fi

echo "Monitoring PID=$PID of service $SERVICE_NAME"

# run powerstat and save output
RUN_TIMESTAMP=$(date +"%Y%m%d_%H%M%S")
OUTPUT_FILE="$RESULTS_DIR/powerstat_$RUN_TIMESTAMP.txt"

# Powerstat monitor with count 30 (2 sec interval for 1 min) as baseline
sudo powerstat -d 0 2 30 > $OUTPUT_FILE &

POWERSTAT_PID=$!

# also monitor powerjoular if installed
if command -v powerjoular &> /dev/null
then
  echo "Running powerjoular for PID $PID"
  powerjoular -p $PID -o "$RESULTS_DIR/powerjoular_$RUN_TIMESTAMP.csv" &
  POWERJOULAR_PID=$!
else
  echo "powerjoular not found, skipping"
fi

# wait until powerstat completes
wait $POWERSTAT_PID

# kill powerjoular if running
if [[ ! -z $POWERJOULAR_PID ]]; then
  kill $POWERJOULAR_PID
fi

# aggregate CPU profile using pprof (if the Go http/pprof endpoint is exposed on localhost:6060)
if curl -s http://localhost:6060/debug/pprof/profile > /dev/null 2>&1
then
  echo "Collecting pprof CPU profile for 30 seconds"
  go tool pprof -seconds=30 http://localhost:6060/debug/pprof/profile > "$RESULTS_DIR/pprof_$RUN_TIMESTAMP.txt"
else
  echo "pprof endpoint not available, skipping CPU profile"
fi

# summarize results
CPU_USAGE=$(top -b -n 1 -p $PID | tail -n +8 | awk '{print $9}' | head -n 1)

# Example: extract powerstat mean watts from output (assumes format includes lines with 'Mean')
MEAN_POWER=$(grep -A 5 'Mean' $OUTPUT_FILE | grep Watts | awk '{print $2}' | head -n 1)


# write summary
SUMMARY_FILE="$RESULTS_DIR/summary.csv"
if ! test -f $SUMMARY_FILE; then
  echo "run_timestamp,mean_power_w,CPU_percent" > $SUMMARY_FILE
fi

echo "$RUN_TIMESTAMP,$MEAN_POWER,$CPU_USAGE" >> $SUMMARY_FILE

echo "Run $RUN_TIMESTAMP summary:"
echo "Mean power (W): $MEAN_POWER"
echo "CPU usage %: $CPU_USAGE"

echo "Data saved in $OUTPUT_FILE and summary in $SUMMARY_FILE"

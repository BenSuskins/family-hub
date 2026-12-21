"""Print where each iOS test failed and the steps that led there.

Usage: ios-test-failures.py <result bundle>
"""
import json
import subprocess
import sys


def results(bundle, *arguments):
    command = ["xcrun", "xcresulttool", "get", "test-results", *arguments, "--path", bundle]
    return json.loads(subprocess.run(command, check=True, capture_output=True, text=True).stdout)


def failures(nodes, test=None):
    """Yield (test identifier, message) for every failure message in the tree."""
    for node in nodes:
        current = node.get("nodeIdentifier") if node.get("nodeType") == "Test Case" else test
        if node.get("nodeType") == "Failure Message":
            yield current, node["name"]
        yield from failures(node.get("children", []), current)


def steps(activities, depth=0):
    for activity in activities:
        yield "  " * depth + activity.get("title", "")
        yield from steps(activity.get("childActivities", []), depth + 1)


def main(bundle):
    messages = {}
    for test, message in failures(results(bundle, "tests").get("testNodes", [])):
        messages.setdefault(test, []).append(message)
    for test, lines in messages.items():
        print(f"\nFAILED {test}")
        for line in lines:
            print(f"  {line}")
        if not test:
            continue
        for run in results(bundle, "activities", "--test-id", test).get("testRuns", []):
            print("  Last steps:")
            for step in list(steps(run.get("activities", [])))[-25:]:
                print(f"    {step[:300]}")


if __name__ == "__main__":
    main(sys.argv[1])

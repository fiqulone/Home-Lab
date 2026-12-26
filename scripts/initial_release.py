import argparse
from pathlib import Path

from github_release import DEFAULT_REPOSITORY, fetch


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("tag")
    parser.add_argument("key", type=Path)
    parser.add_argument("digest")
    parser.add_argument("destination", type=Path)
    args = parser.parse_args()
    fetch(DEFAULT_REPOSITORY, "v0.0.0", args.key, args.destination, initial=(args.tag, args.digest))

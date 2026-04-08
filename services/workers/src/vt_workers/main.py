"""Worker entrypoint (replace with queue consumer loop)."""

import logging
import sys

from vt_workers.config import load_settings


def main() -> None:
    settings = load_settings()
    logging.basicConfig(level=settings.log_level.upper())
    log = logging.getLogger("vt_workers")
    log.info("workers starting (stub)")
    sys.exit(0)


if __name__ == "__main__":
    main()

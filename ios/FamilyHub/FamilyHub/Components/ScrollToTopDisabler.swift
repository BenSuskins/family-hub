import SwiftUI
import UIKit

/// Stops a tap on the status bar or the current tab scrolling to the top, for lists of dates
/// where the top is years ago. Place it in the background of the scroll view's content.
struct ScrollToTopDisabler: UIViewRepresentable {
    func makeUIView(context: Context) -> UIView {
        let view = DetectorView(frame: .zero)
        view.isUserInteractionEnabled = false
        return view
    }

    func updateUIView(_ view: UIView, context: Context) {}

    private final class DetectorView: UIView {
        override func didMoveToWindow() {
            super.didMoveToWindow()
            var ancestor = superview
            while let view = ancestor {
                if let scrollView = view as? UIScrollView {
                    scrollView.scrollsToTop = false
                    return
                }
                ancestor = view.superview
            }
        }
    }
}

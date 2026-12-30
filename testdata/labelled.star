# Recompute the arrangement for each offer: the resolved content width
# can differ from the containing width used during measurement.
def plan(r):
    label, description = r.items
    a, b = r.intrinsic(label), r.intrinsic(description)
    natural = a.max_content
    gap = r.params.gap
    remaining = compose.remaining(r.width, natural, gap)

    # The one-third limit selects the row; it does not inflate its bounds.
    if (natural > px(0) and 3 * natural <= r.width and
        remaining > px(0) and remaining >= b.min_content):
        bounds = compose.widths(compose.extent(natural, gap, b.min_content),
                                compose.extent(natural, gap, b.max_content))
        return True, natural, remaining, bounds

    bounds = compose.widths(max(a.min_content, b.min_content),
                            max(a.max_content, b.max_content))
    return False, r.width, r.width, bounds

def intrinsic(r):
    _, _, _, bounds = plan(r)
    return bounds

def compose_box(r):
    row, label_width, description_width, _ = plan(r)
    label, description = r.items
    first = r.layout_at(label, label_width)
    second = r.layout_at(description, description_width)
    if row:
        return compose.hbox(first, compose.hspace(r.params.gap), second)
    return compose.vbox(first, compose.vspace(r.params.gap), second)
